package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/rboucheron/AI-Labs/qubit-ia/internal/ollama"
	"github.com/rboucheron/AI-Labs/qubit-ia/internal/tools"
)

const maxMessageLength = 4000

type Server struct {
	client        *ollama.Client
	model         string
	workspace     string
	think         bool
	supportsTools bool
	staticDir     string

	chatMu    sync.Mutex
	history   []ollama.Message
	pendingMu sync.Mutex
	pending   *pendingApproval
}

type pendingApproval struct {
	action tools.Action
	result chan bool
}

type chatRequest struct {
	Message string `json:"message"`
}

type approvalRequest struct {
	Approved bool `json:"approved"`
}

func NewServer(client *ollama.Client, model, workspace string, think, supportsTools bool, staticDir string) (*Server, error) {
	absWorkspace, err := filepath.Abs(workspace)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace: %w", err)
	}
	absStatic, err := filepath.Abs(staticDir)
	if err != nil {
		return nil, fmt.Errorf("resolve web assets: %w", err)
	}
	if info, err := os.Stat(filepath.Join(absStatic, "index.html")); err != nil || info.IsDir() {
		return nil, fmt.Errorf("web interface not built; run 'npm install && npm run build' from %s", filepath.Dir(absStatic))
	}
	systemPrompt := "You are qubit-ia, a local software engineering and QA assistant. Inspect before changing files. Use workspace tools carefully. Never claim an action succeeded unless its tool result confirms it. All user-facing communication must be in English."
	return &Server{
		client:        client,
		model:         model,
		workspace:     absWorkspace,
		think:         think,
		supportsTools: supportsTools,
		staticDir:     absStatic,
		history:       []ollama.Message{{Role: "system", Content: systemPrompt}},
	}, nil
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/status", s.handleStatus)
	mux.HandleFunc("POST /api/chat", s.handleChat)
	mux.HandleFunc("POST /api/reset", s.handleReset)
	mux.HandleFunc("GET /api/approval", s.handleGetApproval)
	mux.HandleFunc("POST /api/approval", s.handlePostApproval)
	mux.Handle("/", http.FileServer(http.Dir(s.staticDir)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopbackRequest(r) {
			http.Error(w, "qubit-ia only accepts local connections.", http.StatusForbidden)
			return
		}
		if r.Method == http.MethodPost && (r.URL.Path == "/api/chat" || r.URL.Path == "/api/reset" || r.URL.Path == "/api/approval") {
			if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				http.Error(w, "Cross-origin requests are not allowed.", http.StatusForbidden)
				return
			}
			if origin := r.Header.Get("Origin"); origin != "" {
				parsed, err := url.Parse(origin)
				if err != nil || parsed.Scheme != "http" || parsed.Host != r.Host {
					http.Error(w, "Cross-origin requests are not allowed.", http.StatusForbidden)
					return
				}
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func isLoopbackRequest(r *http.Request) bool {
	host := r.Host
	if parsed, _, err := net.SplitHostPort(host); err == nil {
		host = parsed
	}
	if host != "localhost" {
		ip := net.ParseIP(strings.Trim(host, "[]"))
		if ip == nil || !ip.IsLoopback() {
			return false
		}
	}
	remote, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(remote)
	return ip != nil && ip.IsLoopback()
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	available := s.client.Available(ctx) == nil
	writeJSON(w, http.StatusOK, map[string]any{
		"model":            s.model,
		"workspace":        s.workspace,
		"ollama_available": available,
		"supports_tools":   s.supportsTools,
	})
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	var input chatRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON request."})
		return
	}
	input.Message = strings.TrimSpace(input.Message)
	if len(input.Message) < 2 || len(input.Message) > maxMessageLength {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Message must contain between 2 and 4000 characters."})
		return
	}

	s.chatMu.Lock()
	defer s.chatMu.Unlock()
	s.history = append(s.history, ollama.Message{Role: "user", Content: input.Message})
	executor, err := tools.NewWithApproval(s.workspace, func(action tools.Action) bool {
		return s.requestApproval(r.Context(), action)
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	var definitions []ollama.Tool
	if s.supportsTools {
		definitions = tools.Definitions()
	}
	for step := 0; step < 8; step++ {
		message, chatErr := s.client.Chat(r.Context(), s.model, s.history, definitions, s.think)
		if chatErr != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": chatErr.Error()})
			return
		}
		s.history = append(s.history, message)
		if len(message.ToolCalls) == 0 {
			writeJSON(w, http.StatusOK, map[string]string{"answer": message.Content})
			return
		}
		for _, call := range message.ToolCalls {
			result := executor.Execute(call.Function.Name, call.Function.Arguments)
			s.history = append(s.history, ollama.Message{
				Role:     "tool",
				ToolName: call.Function.Name,
				Content:  result,
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"answer": "Tool-call limit reached for this turn. Please narrow the request."})
}

func (s *Server) requestApproval(ctx context.Context, action tools.Action) bool {
	pending := &pendingApproval{action: action, result: make(chan bool, 1)}
	s.pendingMu.Lock()
	if s.pending != nil {
		s.pendingMu.Unlock()
		return false
	}
	s.pending = pending
	s.pendingMu.Unlock()

	defer func() {
		s.pendingMu.Lock()
		if s.pending == pending {
			s.pending = nil
		}
		s.pendingMu.Unlock()
	}()
	select {
	case approved := <-pending.result:
		return approved
	case <-ctx.Done():
		return false
	}
}

func (s *Server) handleGetApproval(w http.ResponseWriter, _ *http.Request) {
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()
	if s.pending == nil {
		writeJSON(w, http.StatusOK, map[string]any{"pending": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"pending": true, "action": s.pending.action})
}

func (s *Server) handlePostApproval(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	var input approvalRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid approval request."})
		return
	}
	s.pendingMu.Lock()
	pending := s.pending
	if pending != nil {
		s.pending = nil
	}
	s.pendingMu.Unlock()
	if pending == nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "There is no pending action."})
		return
	}
	pending.result <- input.Approved
	writeJSON(w, http.StatusOK, map[string]bool{"approved": input.Approved})
}

func (s *Server) handleReset(w http.ResponseWriter, _ *http.Request) {
	s.chatMu.Lock()
	s.history = s.history[:1]
	s.chatMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]bool{"reset": true})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

package batch

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing"
)

type Store interface {
	List(filterStatus string) ([]ticketing.Ticket, error)
	Update(ticketing.Ticket) (ticketing.Ticket, error)
}

type TicketRunner interface {
	Run(context.Context, string, string, string) (ticketing.Ticket, error)
}

// WorkspaceHook may provide an isolated workspace for a ticket (for example,
// a dedicated Git worktree). The returned workspace is passed to TicketRunner.
type WorkspaceHook interface {
	Prepare(context.Context, ticketing.Ticket, string) (string, error)
}

type Options struct {
	MinPriority   ticketing.Priority
	Limit         int
	Model         string
	DryRun        bool
	Workspace     string
	ReportsDir    string
	WorkspaceHook WorkspaceHook
	Now           func() time.Time
}

type Outcome struct {
	Ticket    ticketing.Ticket
	Status    string
	Reason    string
	Workspace string
}

type Summary struct {
	Outcomes   []Outcome
	ReportPath string
	Processed  int
	Succeeded  int
	Failed     int
	Skipped    int
}

type Orchestrator struct {
	store  Store
	runner TicketRunner
}

func New(store Store, runner TicketRunner) (*Orchestrator, error) {
	if store == nil {
		return nil, fmt.Errorf("ticket store is required")
	}
	if runner == nil {
		return nil, fmt.Errorf("ticket runner is required")
	}
	return &Orchestrator{store: store, runner: runner}, nil
}

func (o *Orchestrator) Run(ctx context.Context, options Options, progress func(Outcome)) (Summary, error) {
	if options.Limit < 0 {
		return Summary{}, fmt.Errorf("limit cannot be negative")
	}
	if options.MinPriority != "" && !validPriority(options.MinPriority) {
		return Summary{}, fmt.Errorf("invalid minimum priority %q", options.MinPriority)
	}
	tickets, err := o.store.List("")
	if err != nil {
		return Summary{}, fmt.Errorf("load ticket backlog: %w", err)
	}
	sort.SliceStable(tickets, func(i, j int) bool {
		pi, pj := priorityRank(tickets[i].Priority), priorityRank(tickets[j].Priority)
		if pi != pj {
			return pi > pj
		}
		if tickets[i].CreatedAt.Equal(tickets[j].CreatedAt) {
			return tickets[i].ID < tickets[j].ID
		}
		return tickets[i].CreatedAt.Before(tickets[j].CreatedAt)
	})

	var summary Summary
	queue := make([]ticketing.Ticket, 0, len(tickets))
	for _, ticket := range tickets {
		if ticket.Status != ticketing.StatusTodo {
			summary.Skipped++
			summary.Outcomes = append(summary.Outcomes, Outcome{Ticket: ticket, Status: "SKIPPED", Reason: "status is " + string(ticket.Status)})
			continue
		}
		if options.MinPriority != "" && priorityRank(ticket.Priority) < priorityRank(options.MinPriority) {
			summary.Skipped++
			summary.Outcomes = append(summary.Outcomes, Outcome{Ticket: ticket, Status: "SKIPPED", Reason: "below minimum priority " + string(options.MinPriority)})
			continue
		}
		queue = append(queue, ticket)
	}
	if options.Limit > 0 && len(queue) > options.Limit {
		for _, ticket := range queue[options.Limit:] {
			summary.Skipped++
			summary.Outcomes = append(summary.Outcomes, Outcome{Ticket: ticket, Status: "SKIPPED", Reason: "session limit reached"})
		}
		queue = queue[:options.Limit]
	}
	for _, ticket := range queue {
		if err := ctx.Err(); err != nil {
			return summary, err
		}
		workspace := options.Workspace
		if workspace == "" {
			workspace = "."
		}
		if options.DryRun {
			outcome := Outcome{Ticket: ticket, Status: "PLANNED", Workspace: workspace}
			summary.Outcomes = append(summary.Outcomes, outcome)
			if progress != nil {
				progress(outcome)
			}
			continue
		}
		if options.WorkspaceHook != nil {
			prepared, hookErr := options.WorkspaceHook.Prepare(ctx, ticket, workspace)
			if hookErr != nil {
				failed := ticket
				failed.Status = ticketing.StatusFailed
				failed.ExecutionLog = "Batch workspace preparation failed: " + hookErr.Error()
				_, persistErr := o.store.Update(failed)
				reason := hookErr.Error()
				if persistErr != nil {
					reason += "; persist FAILED status: " + persistErr.Error()
				}
				outcome := Outcome{Ticket: failed, Status: "FAILED", Reason: reason, Workspace: workspace}
				summary.Failed++
				summary.Processed++
				summary.Outcomes = append(summary.Outcomes, outcome)
				if progress != nil {
					progress(outcome)
				}
				continue
			}
			workspace = prepared
		}
		model := strings.TrimSpace(ticket.AssignedModel)
		if model == "" {
			model = strings.TrimSpace(options.Model)
		}
		updated, runErr := o.runner.Run(ctx, ticket.ID, model, workspace)
		if updated.ID == "" {
			updated = ticket
		}
		if runErr != nil && updated.Status != ticketing.StatusFailed {
			updated.Status = ticketing.StatusFailed
			updated.ExecutionLog = strings.TrimSpace(updated.ExecutionLog + "\nBatch execution failed: " + runErr.Error())
			if persisted, persistErr := o.store.Update(updated); persistErr == nil {
				updated = persisted
			} else {
				runErr = fmt.Errorf("%v; persist FAILED status: %w", runErr, persistErr)
			}
		}
		if status, statusErr := inspectGitStatus(ctx, workspace); statusErr == nil && status != "" {
			updated.ExecutionLog = strings.TrimSpace(updated.ExecutionLog + "\nGit status after execution (changes retained; no destructive reset performed):\n" + status)
			if persisted, persistErr := o.store.Update(updated); persistErr == nil {
				updated = persisted
			}
		}
		outcome := Outcome{Ticket: updated, Workspace: workspace}
		summary.Processed++
		if runErr != nil {
			outcome.Status = "FAILED"
			outcome.Reason = runErr.Error()
			summary.Failed++
		} else {
			outcome.Status = "SUCCESS"
			summary.Succeeded++
		}
		summary.Outcomes = append(summary.Outcomes, outcome)
		if progress != nil {
			progress(outcome)
		}
	}
	if !options.DryRun {
		now := time.Now
		if options.Now != nil {
			now = options.Now
		}
		reportsDir := options.ReportsDir
		if reportsDir == "" {
			reportsDir = filepath.Join(options.Workspace, ".ticket-ai", "reports")
		}
		if options.Workspace == "" {
			reportsDir = filepath.Join(".ticket-ai", "reports")
		}
		if err := os.MkdirAll(reportsDir, 0o700); err != nil {
			return summary, fmt.Errorf("create batch reports directory: %w", err)
		}
		name := "run-" + now().UTC().Format("20060102-150405.000000000") + ".md"
		summary.ReportPath = filepath.Join(reportsDir, name)
		if err := os.WriteFile(summary.ReportPath, []byte(FormatReport(summary)), 0o600); err != nil {
			return summary, fmt.Errorf("write batch report: %w", err)
		}
	}
	return summary, nil
}

func FormatReport(summary Summary) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Scudo AI — batch report\n\n- Processed: %d\n- Succeeded: %d\n- Failed: %d\n- Skipped: %d\n\n", summary.Processed, summary.Succeeded, summary.Failed, summary.Skipped)
	for _, outcome := range summary.Outcomes {
		fmt.Fprintf(&b, "## %s — %s\n\n- Ticket: %s\n- Priority: %s\n", outcome.Status, outcome.Ticket.Title, outcome.Ticket.ID, outcome.Ticket.Priority)
		if outcome.Workspace != "" {
			fmt.Fprintf(&b, "- Workspace: %s\n", outcome.Workspace)
		}
		if outcome.Reason != "" {
			fmt.Fprintf(&b, "- Reason: %s\n", outcome.Reason)
		}
		if outcome.Ticket.ExecutionLog != "" {
			fmt.Fprintf(&b, "\n%s\n", outcome.Ticket.ExecutionLog)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func validPriority(p ticketing.Priority) bool { return priorityRank(p) > 0 }
func priorityRank(p ticketing.Priority) int {
	switch p {
	case ticketing.PriorityCritical:
		return 4
	case ticketing.PriorityHigh:
		return 3
	case ticketing.PriorityMedium:
		return 2
	case ticketing.PriorityLow:
		return 1
	default:
		return 0
	}
}

// inspectGitStatus records workspace mutations without deleting or resetting
// files. A non-Git workspace is valid and simply has no status snapshot.
func inspectGitStatus(ctx context.Context, workspace string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", workspace, "status", "--short", "--untracked-files=normal")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", nil
	}
	return strings.TrimSpace(string(output)), nil
}

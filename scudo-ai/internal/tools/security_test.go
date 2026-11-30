package tools

import (
	"strings"
	"testing"
)

func TestValidateCommand(t *testing.T) {
	tests := []struct {
		command string
		wantErr bool
	}{
		{"git status --short", false},
		{"go test ./...", false},
		{"npm run build", false},
		{"rm -rf .", true},
		{"sudo ls", true},
		{"sh -c 'cat .env'", true},
		{"git push origin main", true},
		{"git reset --hard", true},
		{"find . -delete", true},
		{"cat ../private.txt", true},
		{"cat /etc/passwd", true},
		{"cat .env.local", true},
		{"git status; rm -rf .", true},
		{"echo $(whoami)", true},
		{"curl https://example.com", true},
		{"git -c alias.pwn=!sh status", true},
		{"git show HEAD:.env", true},
		{"npm install", true},
		{"npm view react", true},
		{"go env -w GOPROXY=off", true},
		{"go get example.com/module", true},
		{"go run ./cmd/app", true},
		{"rg --hidden password .", true},
		{"grep -R password .", true},
	}
	for _, test := range tests {
		t.Run(test.command, func(t *testing.T) {
			_, err := validateCommand(test.command)
			if (err != nil) != test.wantErr {
				t.Fatalf("validateCommand() error = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}

func TestSensitivePath(t *testing.T) {
	for _, path := range []string{".env", ".env.production", ".ssh/id_ed25519", "config/credentials.json", "certs/client.pem", ".config/gcloud/credentials.json", ".terraform"} {
		if !isSensitivePath(path) {
			t.Errorf("%q should be sensitive", path)
		}
	}
	if isSensitivePath("src/main.go") {
		t.Fatal("ordinary source file marked sensitive")
	}
}

func TestSafePathRejectsSensitiveAndOutsidePaths(t *testing.T) {
	root := t.TempDir()
	executor, err := NewWithApproval(root, func(Action) bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{".env", ".ssh/id_ed25519", "../outside.txt", "/etc/passwd"} {
		if _, err := executor.safePath(path); err == nil {
			t.Errorf("safePath(%q) should be rejected", path)
		}
	}
	if _, err := executor.safePath("src/main.go"); err != nil {
		t.Fatalf("safe workspace path rejected: %v", err)
	}
}

func TestWriteApprovalIncludesTargetAndPreview(t *testing.T) {
	root := t.TempDir()
	var received Action
	executor, err := NewWithApproval(root, func(action Action) bool { received = action; return false })
	if err != nil {
		t.Fatal(err)
	}
	result := executor.Execute("write_file", map[string]any{"path": "src/main.go", "content": "package main"})
	if !strings.Contains(result, "cancelled") {
		t.Fatalf("expected cancellation, got %q", result)
	}
	if received.Target != "src/main.go" || received.Preview != "package main" || received.Risk != "high" {
		t.Fatalf("unexpected approval details: %#v", received)
	}
}

func TestActionStringContainsReviewDetails(t *testing.T) {
	value := (Action{Tool: "run_cmd", Summary: "Run command", Command: "go test ./...", Workspace: "/tmp/project", Risk: "high", Reason: "The command executes project code."}).String()
	for _, expected := range []string{"COMMAND: go test ./...", "WORKSPACE: /tmp/project", "RISK: HIGH"} {
		if !strings.Contains(value, expected) {
			t.Errorf("approval preview missing %q", expected)
		}
	}
}

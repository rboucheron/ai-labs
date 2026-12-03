package runner

import (
	"strings"
	"testing"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing"
)

func TestPromptBuilderIncludesTicketAndExecutionRules(t *testing.T) {
	prompt := (PromptBuilder{}).Build(ticketing.Ticket{
		Title: "Add health endpoint", Description: "Expose /health.", AcceptanceCriteria: "GET /health returns 200.",
	})
	for _, want := range []string{"Add health endpoint", "Expose /health.", "GET /health returns 200.", "inspect the project", "Run relevant tests", "without asking questions"} {
		if !strings.Contains(strings.ToLower(prompt.System+"\n"+prompt.User), strings.ToLower(want)) {
			t.Errorf("prompt does not contain %q", want)
		}
	}
}

func TestPromptBuilderHandlesEmptyOptionalFields(t *testing.T) {
	prompt := (PromptBuilder{}).Build(ticketing.Ticket{Title: "Minimal ticket"})
	if !strings.Contains(prompt.User, "(No additional details provided.)") {
		t.Fatal("empty fields should be explicit")
	}
}

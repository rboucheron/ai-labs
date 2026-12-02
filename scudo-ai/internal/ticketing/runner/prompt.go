package runner

import (
	"fmt"
	"strings"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing"
)

// Prompt contains the system and user messages sent to the autonomous agent.
type Prompt struct {
	System string
	User   string
}

// PromptBuilder converts a ticket into a strict, execution-oriented prompt.
type PromptBuilder struct{}

func (PromptBuilder) Build(ticket ticketing.Ticket) Prompt {
	system := strings.Join([]string{
		"You are scudo-ai, an autonomous software engineering agent operating inside one explicitly scoped project workspace.",
		"Work without asking the user questions or requesting interactive approval. The ticket is the complete task specification.",
		"First inspect the project structure, relevant source files, and existing conventions before editing.",
		"Implement the requested solution in the current workspace only. Never access files outside the workspace.",
		"Use only the tools and commands exposed to you. Security guards are mandatory and cannot be bypassed or worked around.",
		"Do not attempt shell interpreters, command chaining, network access, privilege escalation, destructive commands, secret access, or hidden credential files.",
		"Run relevant tests and validation commands that are permitted by the workspace security policy. Report any validation you cannot run.",
		"Do not claim tests or changes succeeded unless tool results confirm them.",
		"When implementation and validation are complete, stop. Do not ask questions or wait for further instructions.",
		"Finish with a concise summary of changes, tests executed, and remaining limitations.",
	}, "\n")
	user := fmt.Sprintf("## Ticket: %s\n\n## Description\n%s\n\n## Acceptance criteria and constraints\n%s\n\n## Execution instructions\n1. Inspect the current project context.\n2. Implement the ticket in this workspace.\n3. Verify every acceptance criterion and run relevant permitted tests.\n4. Summarize changed files, validation results, and any unmet criteria.\n5. Stop without asking questions.\n",
		ticket.Title, emptyAsNone(ticket.Description), emptyAsNone(ticket.AcceptanceCriteria))
	return Prompt{System: system, User: user}
}

func emptyAsNone(value string) string {
	if strings.TrimSpace(value) == "" {
		return "(No additional details provided.)"
	}
	return value
}

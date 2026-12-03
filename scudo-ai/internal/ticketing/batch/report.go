package batch

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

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

func writeReport(options Options, summary Summary) (string, error) {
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
		return "", fmt.Errorf("create batch reports directory: %w", err)
	}
	name := "run-" + now().UTC().Format("20060102-150405.000000000") + ".md"
	reportPath := filepath.Join(reportsDir, name)
	if err := os.WriteFile(reportPath, []byte(FormatReport(summary)), 0o600); err != nil {
		return "", fmt.Errorf("write batch report: %w", err)
	}
	return reportPath, nil
}

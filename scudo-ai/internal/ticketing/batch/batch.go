package batch

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/rboucheron/AI-Labs/scudo-ai/internal/ticketing"
)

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
	sortTickets(tickets)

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
			return summary, fmt.Errorf("run ticket batch: %w", err)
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
		reportPath, err := writeReport(options, summary)
		if err != nil {
			return summary, err
		}
		summary.ReportPath = reportPath
	}
	return summary, nil
}

func validPriority(priority ticketing.Priority) bool {
	return priorityRank(priority) > 0
}

func priorityRank(priority ticketing.Priority) int {
	switch priority {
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

func sortTickets(tickets []ticketing.Ticket) {
	sort.SliceStable(tickets, func(i, j int) bool {
		leftRank, rightRank := priorityRank(tickets[i].Priority), priorityRank(tickets[j].Priority)
		if leftRank != rightRank {
			return leftRank > rightRank
		}
		if tickets[i].CreatedAt.Equal(tickets[j].CreatedAt) {
			return tickets[i].ID < tickets[j].ID
		}
		return tickets[i].CreatedAt.Before(tickets[j].CreatedAt)
	})
}

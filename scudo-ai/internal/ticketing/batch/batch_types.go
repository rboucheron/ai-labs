package batch

import (
	"context"
	"fmt"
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

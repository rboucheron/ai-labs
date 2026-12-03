package ticketing

import (
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrNotInitialized   = errors.New("ticketing project is not initialized")
	ErrNotFound         = errors.New("ticket not found")
	ErrInvalidTicket    = errors.New("invalid ticket")
	ErrInvalidMicroTask = errors.New("invalid micro-task")
)

// Status represents the lifecycle state of a ticket.
type Status string

const (
	StatusTodo       Status = "TODO"
	StatusInProgress Status = "IN_PROGRESS"
	StatusReview     Status = "REVIEW"
	StatusDone       Status = "DONE"
	StatusFailed     Status = "FAILED"
)

// Priority represents the relative importance of a ticket.
type Priority string

const (
	PriorityLow      Priority = "LOW"
	PriorityMedium   Priority = "MEDIUM"
	PriorityHigh     Priority = "HIGH"
	PriorityCritical Priority = "CRITICAL"
)

// Ticket is a project-scoped unit of work that can later be processed by an agent.
type Ticket struct {
	ID                 string      `json:"id"`
	Title              string      `json:"title"`
	Description        string      `json:"description"`
	AcceptanceCriteria string      `json:"acceptanceCriteria"`
	Status             Status      `json:"status"`
	Priority           Priority    `json:"priority"`
	AssignedModel      string      `json:"assignedModel,omitempty"`
	ExecutionLog       string      `json:"executionLog,omitempty"`
	VerifyCmd          string      `json:"verifyCmd,omitempty"`
	MicroTasks         []MicroTask `json:"micro_tasks,omitempty"`
	CreatedAt          time.Time   `json:"createdAt"`
	UpdatedAt          time.Time   `json:"updatedAt"`
}

// MicroTask is an ordered, atomic unit of work belonging to a parent ticket.
type MicroTask struct {
	ID                  string    `json:"id"`
	TicketID            string    `json:"ticket_id"`
	SequenceOrder       int       `json:"sequence_order"`
	Title               string    `json:"title"`
	Description         string    `json:"description,omitempty"`
	AcceptanceCriteria  string    `json:"acceptance_criteria,omitempty"`
	TargetFile          string    `json:"target_file,omitempty"`
	DependencyContracts []string  `json:"dependency_contracts,omitempty"`
	Skills              []string  `json:"skills,omitempty"`
	VerifyCmd           string    `json:"verify_cmd,omitempty"`
	Status              Status    `json:"status"`
	HandoffSummary      string    `json:"handoff_summary,omitempty"`
	CreatedAt           time.Time `json:"created_at,omitempty"`
	UpdatedAt           time.Time `json:"updated_at,omitempty"`
}

const MaxPlanMicroTasks = 100

// ExecutionPlan is the parent ticket and its persisted ordered micro-tasks.
type ExecutionPlan struct {
	Ticket     Ticket      `json:"ticket"`
	MicroTasks []MicroTask `json:"micro_tasks"`
}

func (s Status) valid() bool {
	switch s {
	case StatusTodo, StatusInProgress, StatusReview, StatusDone, StatusFailed:
		return true
	default:
		return false
	}
}

func (p Priority) valid() bool {
	switch p {
	case PriorityLow, PriorityMedium, PriorityHigh, PriorityCritical:
		return true
	default:
		return false
	}
}

func normalizeTicket(ticket *Ticket) error {
	ticket.Title = strings.TrimSpace(ticket.Title)
	if ticket.Title == "" {
		return fmt.Errorf("%w: title is required", ErrInvalidTicket)
	}
	if ticket.Status == "" {
		ticket.Status = StatusTodo
	}
	if !ticket.Status.valid() {
		return fmt.Errorf("%w: unsupported status %q", ErrInvalidTicket, ticket.Status)
	}
	if ticket.Priority == "" {
		ticket.Priority = PriorityMedium
	}
	if !ticket.Priority.valid() {
		return fmt.Errorf("%w: unsupported priority %q", ErrInvalidTicket, ticket.Priority)
	}
	return nil
}

func normalizeMicroTask(task *MicroTask) error {
	task.Title = strings.TrimSpace(task.Title)
	if task.Title == "" {
		return fmt.Errorf("%w: micro-task title is required", ErrInvalidMicroTask)
	}
	if task.SequenceOrder < 1 {
		return fmt.Errorf("%w: sequence order must be positive", ErrInvalidMicroTask)
	}
	if task.Status == "" {
		task.Status = StatusTodo
	}
	if !task.Status.valid() {
		return fmt.Errorf("%w: unsupported status %q", ErrInvalidMicroTask, task.Status)
	}
	return nil
}

func newID() (string, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", fmt.Errorf("generate ticket ID: %w", err)
	}
	id[6] = (id[6] & 0x0f) | 0x40
	id[8] = (id[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		id[0:4], id[4:6], id[6:8], id[8:10], id[10:16]), nil
}

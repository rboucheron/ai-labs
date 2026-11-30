package ticketing

import (
	"crypto/rand"
	"fmt"
	"strings"
	"time"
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
	ID                 string    `json:"id"`
	Title              string    `json:"title"`
	Description        string    `json:"description"`
	AcceptanceCriteria string    `json:"acceptanceCriteria"`
	Status             Status    `json:"status"`
	Priority           Priority  `json:"priority"`
	AssignedModel      string    `json:"assignedModel,omitempty"`
	ExecutionLog       string    `json:"executionLog,omitempty"`
	CreatedAt          time.Time `json:"createdAt"`
	UpdatedAt          time.Time `json:"updatedAt"`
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

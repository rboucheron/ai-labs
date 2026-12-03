package ticketing

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Create inserts a ticket and returns the persisted value.
func (s *Store) Create(ticket Ticket) (Ticket, error) {
	if s == nil || s.db == nil {
		return Ticket{}, ErrNotInitialized
	}
	if err := normalizeTicket(&ticket); err != nil {
		return Ticket{}, err
	}
	if ticket.ID == "" {
		id, err := newID()
		if err != nil {
			return Ticket{}, err
		}
		ticket.ID = id
	}
	now := time.Now().UTC()
	ticket.CreatedAt = now
	ticket.UpdatedAt = now
	_, err := s.db.Exec(`INSERT INTO tickets
		(id, title, description, acceptance_criteria, status, priority, assigned_model, execution_log, verify_cmd, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ticket.ID, ticket.Title, ticket.Description, ticket.AcceptanceCriteria,
		ticket.Status, ticket.Priority, ticket.AssignedModel, ticket.ExecutionLog, ticket.VerifyCmd,
		now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
	if err != nil {
		return Ticket{}, fmt.Errorf("create ticket: %w", err)
	}
	return ticket, nil
}

// GetByID returns one ticket by its identifier.
func (s *Store) GetByID(id string) (Ticket, error) {
	if s == nil || s.db == nil {
		return Ticket{}, ErrNotInitialized
	}
	ticket, err := scanTicket(s.db.QueryRow(`SELECT id, title, description, acceptance_criteria, status, priority,
		assigned_model, execution_log, verify_cmd, created_at, updated_at FROM tickets WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Ticket{}, ErrNotFound
	}
	if err != nil {
		return Ticket{}, fmt.Errorf("get ticket: %w", err)
	}
	ticket.MicroTasks, err = s.GetMicroTasksByTicketID(ticket.ID)
	if err != nil {
		return Ticket{}, fmt.Errorf("load ticket micro-tasks: %w", err)
	}
	return ticket, nil
}

// Update replaces the mutable fields of an existing ticket.
func (s *Store) Update(ticket Ticket) (Ticket, error) {
	if s == nil || s.db == nil {
		return Ticket{}, ErrNotInitialized
	}
	if strings.TrimSpace(ticket.ID) == "" {
		return Ticket{}, fmt.Errorf("%w: ID is required", ErrInvalidTicket)
	}
	if err := normalizeTicket(&ticket); err != nil {
		return Ticket{}, err
	}
	now := time.Now().UTC()
	result, err := s.db.Exec(`UPDATE tickets SET title = ?, description = ?, acceptance_criteria = ?,
		status = ?, priority = ?, assigned_model = ?, execution_log = ?, verify_cmd = ?, updated_at = ? WHERE id = ?`,
		ticket.Title, ticket.Description, ticket.AcceptanceCriteria, ticket.Status, ticket.Priority,
		ticket.AssignedModel, ticket.ExecutionLog, ticket.VerifyCmd, now.Format(time.RFC3339Nano), ticket.ID)
	if err != nil {
		return Ticket{}, fmt.Errorf("update ticket: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Ticket{}, fmt.Errorf("check updated ticket: %w", err)
	}
	if affected == 0 {
		return Ticket{}, ErrNotFound
	}
	return s.GetByID(ticket.ID)
}

// Delete removes a ticket by its identifier.
func (s *Store) Delete(id string) (err error) {
	if s == nil || s.db == nil {
		return ErrNotInitialized
	}
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin ticket deletion: %w", err)
	}
	defer func() {
		if rollbackErr := tx.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			err = errors.Join(err, fmt.Errorf("rollback ticket deletion: %w", rollbackErr))
		}
	}()
	if _, err := tx.Exec("DELETE FROM micro_tasks WHERE ticket_id = ?", id); err != nil {
		return fmt.Errorf("delete ticket micro_tasks: %w", err)
	}
	result, err := tx.Exec("DELETE FROM tickets WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("delete ticket: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check deleted ticket: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit ticket deletion: %w", err)
	}
	return nil
}

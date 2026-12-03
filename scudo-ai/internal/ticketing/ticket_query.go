package ticketing

import (
	"errors"
	"fmt"
	"time"
)

// List returns all tickets, optionally filtered by status.
func (s *Store) List(filterStatus string) (tickets []Ticket, err error) {
	if s == nil || s.db == nil {
		return nil, ErrNotInitialized
	}
	if filterStatus != "" && !Status(filterStatus).valid() {
		return nil, fmt.Errorf("%w: unsupported status %q", ErrInvalidTicket, filterStatus)
	}
	query := `SELECT id, title, description, acceptance_criteria, status, priority,
		assigned_model, execution_log, verify_cmd, created_at, updated_at FROM tickets`
	args := []any{}
	if filterStatus != "" {
		query += " WHERE status = ?"
		args = append(args, filterStatus)
	}
	query += " ORDER BY created_at ASC, id ASC"
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("list tickets: %w", err)
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close ticket rows: %w", closeErr))
		}
	}()
	tickets = make([]Ticket, 0)
	for rows.Next() {
		ticket, err := scanTicket(rows)
		if err != nil {
			return nil, fmt.Errorf("scan ticket: %w", err)
		}
		tickets = append(tickets, ticket)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tickets: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close ticket rows: %w", err)
	}
	for i := range tickets {
		tickets[i].MicroTasks, err = s.GetMicroTasksByTicketID(tickets[i].ID)
		if err != nil {
			return nil, fmt.Errorf("load micro-tasks for ticket %s: %w", tickets[i].ID, err)
		}
	}
	return tickets, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanTicket(row rowScanner) (Ticket, error) {
	var ticket Ticket
	var createdAt, updatedAt string
	err := row.Scan(&ticket.ID, &ticket.Title, &ticket.Description, &ticket.AcceptanceCriteria,
		&ticket.Status, &ticket.Priority, &ticket.AssignedModel, &ticket.ExecutionLog, &ticket.VerifyCmd,
		&createdAt, &updatedAt)
	if err != nil {
		return Ticket{}, err
	}
	ticket.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return Ticket{}, fmt.Errorf("parse created_at: %w", err)
	}
	ticket.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt)
	if err != nil {
		return Ticket{}, fmt.Errorf("parse updated_at: %w", err)
	}
	return ticket, nil
}

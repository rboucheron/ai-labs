package ticketing

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// ImportPlan creates a parent ticket and its ordered micro-tasks atomically.
func (s *Store) ImportPlan(ticket Ticket, tasks []MicroTask) (result Ticket, err error) {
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
	ticket.CreatedAt, ticket.UpdatedAt = now, now
	tasks, err = prepareMicroTasks(ticket.ID, tasks)
	if err != nil {
		return Ticket{}, err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return Ticket{}, fmt.Errorf("begin plan import: %w", err)
	}
	defer func() {
		if rollbackErr := tx.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			err = errors.Join(err, fmt.Errorf("rollback plan import: %w", rollbackErr))
		}
	}()
	_, err = tx.Exec(`INSERT INTO tickets
		(id, title, description, acceptance_criteria, status, priority, assigned_model,
		execution_log, verify_cmd, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ticket.ID, ticket.Title, ticket.Description, ticket.AcceptanceCriteria, ticket.Status,
		ticket.Priority, ticket.AssignedModel, ticket.ExecutionLog, ticket.VerifyCmd,
		now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
	if err != nil {
		return Ticket{}, fmt.Errorf("import parent ticket: %w", err)
	}
	if err := insertMicroTasks(tx, tasks); err != nil {
		return Ticket{}, err
	}
	if err := tx.Commit(); err != nil {
		return Ticket{}, fmt.Errorf("commit plan import: %w", err)
	}
	ticket.MicroTasks = tasks
	return ticket, nil
}

func prepareMicroTasks(ticketID string, tasks []MicroTask) ([]MicroTask, error) {
	prepared := append([]MicroTask(nil), tasks...)
	seenOrders := make(map[int]struct{}, len(prepared))
	for i := range prepared {
		task := &prepared[i]
		if task.SequenceOrder == 0 {
			task.SequenceOrder = i + 1
		}
		if err := normalizeMicroTask(task); err != nil {
			return nil, err
		}
		if _, exists := seenOrders[task.SequenceOrder]; exists {
			return nil, fmt.Errorf("%w: duplicate sequence order %d", ErrInvalidMicroTask, task.SequenceOrder)
		}
		seenOrders[task.SequenceOrder] = struct{}{}
		task.TicketID = ticketID
		if task.DependencyContracts == nil {
			task.DependencyContracts = []string{}
		}
		if task.Skills == nil {
			task.Skills = []string{}
		}
		if task.ID == "" {
			id, err := newID()
			if err != nil {
				return nil, err
			}
			task.ID = id
		}
		now := time.Now().UTC()
		task.CreatedAt, task.UpdatedAt = now, now
	}
	return prepared, nil
}

func insertMicroTasks(tx *sql.Tx, tasks []MicroTask) error {
	for _, task := range tasks {
		contracts, err := json.Marshal(task.DependencyContracts)
		if err != nil {
			return fmt.Errorf("encode micro-task dependency contracts: %w", err)
		}
		skills, err := json.Marshal(task.Skills)
		if err != nil {
			return fmt.Errorf("encode micro-task skills: %w", err)
		}
		_, err = tx.Exec(`INSERT INTO micro_tasks
			(id, ticket_id, sequence_order, title, description, acceptance_criteria,
			target_file, dependency_contracts, skills, verify_cmd, status, handoff_summary, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			task.ID, task.TicketID, task.SequenceOrder, task.Title, task.Description,
			task.AcceptanceCriteria, task.TargetFile, string(contracts), string(skills), task.VerifyCmd,
			task.Status, task.HandoffSummary, task.CreatedAt.Format(time.RFC3339Nano),
			task.UpdatedAt.Format(time.RFC3339Nano))
		if err != nil {
			return fmt.Errorf("create micro-task %q: %w", task.Title, err)
		}
	}
	return nil
}

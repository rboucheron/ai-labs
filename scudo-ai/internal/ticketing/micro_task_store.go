package ticketing

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// CreateMicroTasksBatch inserts an ordered set of micro-tasks atomically.
func (s *Store) CreateMicroTasksBatch(ticketID string, tasks []MicroTask) ([]MicroTask, error) {
	if s == nil || s.db == nil {
		return nil, ErrNotInitialized
	}
	ticketID = strings.TrimSpace(ticketID)
	if ticketID == "" {
		return nil, fmt.Errorf("%w: ticket ID is required", ErrInvalidMicroTask)
	}
	tasks, err := prepareMicroTasks(ticketID, tasks)
	if err != nil {
		return nil, err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("begin micro-task batch: %w", err)
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRow("SELECT 1 FROM tickets WHERE id = ?", ticketID).Scan(&exists); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("check parent ticket: %w", err)
	}
	if err := insertMicroTasks(tx, tasks); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit micro-task batch: %w", err)
	}
	return tasks, nil
}

// GetMicroTasksByTicketID returns a ticket's micro-tasks in execution order.
func (s *Store) GetMicroTasksByTicketID(ticketID string) ([]MicroTask, error) {
	if s == nil || s.db == nil {
		return nil, ErrNotInitialized
	}
	rows, err := s.db.Query(`SELECT id, ticket_id, sequence_order, title, description,
		acceptance_criteria, target_file, dependency_contracts, skills, verify_cmd, status,
		handoff_summary, created_at, updated_at
		FROM micro_tasks WHERE ticket_id = ? ORDER BY sequence_order ASC, id ASC`, ticketID)
	if err != nil {
		return nil, fmt.Errorf("list micro-tasks: %w", err)
	}
	defer rows.Close()

	tasks := make([]MicroTask, 0)
	for rows.Next() {
		task, err := scanMicroTask(rows)
		if err != nil {
			return nil, fmt.Errorf("scan micro-task: %w", err)
		}
		tasks = append(tasks, task)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate micro-tasks: %w", err)
	}
	return tasks, nil
}

// UpdateMicroTaskStatus changes the lifecycle status of one micro-task.
func (s *Store) UpdateMicroTaskStatus(id string, status Status) error {
	if s == nil || s.db == nil {
		return ErrNotInitialized
	}
	if !status.valid() {
		return fmt.Errorf("%w: unsupported status %q", ErrInvalidMicroTask, status)
	}
	result, err := s.db.Exec(`UPDATE micro_tasks SET status = ?, updated_at = ? WHERE id = ?`,
		status, time.Now().UTC().Format(time.RFC3339Nano), id)
	if err != nil {
		return fmt.Errorf("update micro-task status: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check updated micro-task: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// SaveHandoffSummary persists the minimal context passed to the next task.
func (s *Store) SaveHandoffSummary(id, summary string) error {
	if s == nil || s.db == nil {
		return ErrNotInitialized
	}
	result, err := s.db.Exec(`UPDATE micro_tasks SET handoff_summary = ?, updated_at = ? WHERE id = ?`,
		strings.TrimSpace(summary), time.Now().UTC().Format(time.RFC3339Nano), id)
	if err != nil {
		return fmt.Errorf("save micro-task handoff summary: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("check saved micro-task handoff: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

// ImportPlan creates a parent ticket and its ordered micro-tasks atomically.
func (s *Store) ImportPlan(ticket Ticket, tasks []MicroTask) (Ticket, error) {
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
	tasks, err := prepareMicroTasks(ticket.ID, tasks)
	if err != nil {
		return Ticket{}, err
	}

	tx, err := s.db.Begin()
	if err != nil {
		return Ticket{}, fmt.Errorf("begin plan import: %w", err)
	}
	defer tx.Rollback()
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

type sqlExecer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

func insertMicroTasks(exec sqlExecer, tasks []MicroTask) error {
	for _, task := range tasks {
		contracts, err := json.Marshal(task.DependencyContracts)
		if err != nil {
			return fmt.Errorf("encode micro-task dependency contracts: %w", err)
		}
		skills, err := json.Marshal(task.Skills)
		if err != nil {
			return fmt.Errorf("encode micro-task skills: %w", err)
		}
		_, err = exec.Exec(`INSERT INTO micro_tasks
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

type microTaskScanner interface {
	Scan(dest ...any) error
}

func scanMicroTask(row microTaskScanner) (MicroTask, error) {
	var task MicroTask
	var contracts, skills, createdAt, updatedAt string
	err := row.Scan(&task.ID, &task.TicketID, &task.SequenceOrder, &task.Title, &task.Description,
		&task.AcceptanceCriteria, &task.TargetFile, &contracts, &skills, &task.VerifyCmd, &task.Status,
		&task.HandoffSummary, &createdAt, &updatedAt)
	if err != nil {
		return MicroTask{}, err
	}
	if err := json.Unmarshal([]byte(contracts), &task.DependencyContracts); err != nil {
		return MicroTask{}, fmt.Errorf("decode dependency contracts: %w", err)
	}
	if err := json.Unmarshal([]byte(skills), &task.Skills); err != nil {
		return MicroTask{}, fmt.Errorf("decode skills: %w", err)
	}
	task.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return MicroTask{}, fmt.Errorf("parse created_at: %w", err)
	}
	task.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt)
	if err != nil {
		return MicroTask{}, fmt.Errorf("parse updated_at: %w", err)
	}
	return task, nil
}

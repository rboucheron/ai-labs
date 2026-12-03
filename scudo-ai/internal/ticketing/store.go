package ticketing

import (
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schemaFS embed.FS

const (
	projectDirName = ".ticket-ai"
	databaseName   = "tickets.db"
	schemaName     = "schema.sql"
)

var (
	ErrNotInitialized   = errors.New("ticketing project is not initialized")
	ErrNotFound         = errors.New("ticket not found")
	ErrInvalidTicket    = errors.New("invalid ticket")
	ErrInvalidMicroTask = errors.New("invalid micro-task")
)

// Store provides SQLite persistence for one project.
type Store struct {
	db *sql.DB
}

// InitProject creates the project-local ticketing directory, schema and database.
func InitProject(rootPath string) error {
	root, err := filepath.Abs(rootPath)
	if err != nil {
		return fmt.Errorf("resolve project path: %w", err)
	}
	info, err := os.Stat(root)
	if err != nil {
		return fmt.Errorf("inspect project path: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("project path %q is not a directory", root)
	}

	dataDir := filepath.Join(root, projectDirName)
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return fmt.Errorf("create ticketing directory: %w", err)
	}
	if err := ensureGitignore(root); err != nil {
		return err
	}

	schema, err := schemaFS.ReadFile(schemaName)
	if err != nil {
		return fmt.Errorf("read embedded schema: %w", err)
	}
	schemaPath := filepath.Join(dataDir, schemaName)
	if err := writeSchemaIfMissing(schemaPath, schema); err != nil {
		return err
	}

	db, err := sql.Open("sqlite", filepath.Join(dataDir, databaseName))
	if err != nil {
		return fmt.Errorf("open ticket database: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		return fmt.Errorf("enable ticket foreign keys: %w", err)
	}
	if err := migrate(db); err != nil {
		return fmt.Errorf("initialize ticket database: %w", err)
	}
	return nil
}

func writeSchemaIfMissing(path string, schema []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err == nil {
		if _, writeErr := file.Write(schema); writeErr != nil {
			_ = file.Close()
			return fmt.Errorf("write ticket schema: %w", writeErr)
		}
		if closeErr := file.Close(); closeErr != nil {
			return fmt.Errorf("close ticket schema: %w", closeErr)
		}
		return nil
	}
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	return fmt.Errorf("create ticket schema: %w", err)
}

func migrate(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("begin schema migration: %w", err)
	}
	defer tx.Rollback()

	schema, err := schemaFS.ReadFile(schemaName)
	if err != nil {
		return fmt.Errorf("read embedded schema: %w", err)
	}
	if _, err := tx.Exec(string(schema)); err != nil {
		return fmt.Errorf("apply schema: %w", err)
	}

	hasVerifyCmd := false
	rows, err := tx.Query("PRAGMA table_info(tickets)")
	if err != nil {
		return fmt.Errorf("inspect ticket schema: %w", err)
	}
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			_ = rows.Close()
			return fmt.Errorf("read ticket schema: %w", err)
		}
		if name == "verify_cmd" {
			hasVerifyCmd = true
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("iterate ticket schema: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close ticket schema: %w", err)
	}
	if !hasVerifyCmd {
		if _, err := tx.Exec("ALTER TABLE tickets ADD COLUMN verify_cmd TEXT NOT NULL DEFAULT ''"); err != nil {
			return fmt.Errorf("add ticket verify_cmd column: %w", err)
		}
	}
	if err := ensureMicroTaskVerifyCmd(tx); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit schema migration: %w", err)
	}
	return nil
}

func ensureMicroTaskVerifyCmd(tx *sql.Tx) error {
	rows, err := tx.Query("PRAGMA table_info(micro_tasks)")
	if err != nil {
		return fmt.Errorf("inspect micro-task schema: %w", err)
	}
	hasVerifyCmd := false
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			_ = rows.Close()
			return fmt.Errorf("read micro-task schema: %w", err)
		}
		if name == "verify_cmd" {
			hasVerifyCmd = true
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("iterate micro-task schema: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close micro-task schema: %w", err)
	}
	if !hasVerifyCmd {
		if _, err := tx.Exec("ALTER TABLE micro_tasks ADD COLUMN verify_cmd TEXT NOT NULL DEFAULT ''"); err != nil {
			return fmt.Errorf("add micro-task verify_cmd column: %w", err)
		}
	}
	return nil
}

func ensureGitignore(root string) error {
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("inspect git directory: %w", err)
	}

	path := filepath.Join(root, ".gitignore")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return fmt.Errorf("open project .gitignore: %w", err)
	}
	defer file.Close()

	content, err := io.ReadAll(file)
	if err != nil {
		return fmt.Errorf("read project .gitignore: %w", err)
	}
	for _, line := range strings.Split(string(content), "\n") {
		if strings.TrimSpace(line) == projectDirName || strings.TrimSpace(line) == projectDirName+"/" {
			return nil
		}
	}
	if len(content) > 0 && content[len(content)-1] != '\n' {
		content = append(content, '\n')
	}
	content = append(content, []byte(projectDirName+"/\n")...)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		return fmt.Errorf("update project .gitignore: %w", err)
	}
	return nil
}

// FindProjectRoot walks upwards from startPath until it finds .ticket-ai.
func FindProjectRoot(startPath string) (string, error) {
	current, err := filepath.Abs(startPath)
	if err != nil {
		return "", fmt.Errorf("resolve start path: %w", err)
	}
	info, err := os.Stat(current)
	if err != nil {
		return "", fmt.Errorf("inspect start path: %w", err)
	}
	if !info.IsDir() {
		current = filepath.Dir(current)
	}

	for {
		candidate := filepath.Join(current, projectDirName)
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return current, nil
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("inspect ticketing directory: %w", err)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", ErrNotInitialized
		}
		current = parent
	}
}

// Open opens an already initialized project store.
func Open(rootPath string) (*Store, error) {
	root, err := filepath.Abs(rootPath)
	if err != nil {
		return nil, fmt.Errorf("resolve project path: %w", err)
	}
	dataDir := filepath.Join(root, projectDirName)
	info, err := os.Stat(dataDir)
	if err != nil || !info.IsDir() {
		return nil, ErrNotInitialized
	}
	dbPath := filepath.Join(dataDir, databaseName)
	dbInfo, err := os.Stat(dbPath)
	if err != nil || !dbInfo.Mode().IsRegular() {
		return nil, ErrNotInitialized
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open ticket database: %w", err)
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("connect to ticket database: %w", err)
	}
	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("enable ticket foreign keys: %w", err)
	}
	if err := migrate(db); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate ticket database: %w", err)
	}
	return &Store{db: db}, nil
}

// Close releases the underlying database connection.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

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

// List returns all tickets, optionally filtered by status.
func (s *Store) List(filterStatus string) ([]Ticket, error) {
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
	defer rows.Close()
	tickets := make([]Ticket, 0)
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
func (s *Store) Delete(id string) error {
	if s == nil || s.db == nil {
		return ErrNotInitialized
	}
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin ticket deletion: %w", err)
	}
	defer tx.Rollback()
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

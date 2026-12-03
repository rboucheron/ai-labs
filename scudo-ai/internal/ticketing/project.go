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

	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schemaFS embed.FS

const (
	projectDirName = ".ticket-ai"
	databaseName   = "tickets.db"
	schemaName     = "schema.sql"
)

// InitProject creates the project-local ticketing directory, schema and database.
func InitProject(rootPath string) (retErr error) {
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
	defer func() {
		if err := db.Close(); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("close ticket database: %w", err))
		}
	}()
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
			return errors.Join(fmt.Errorf("write ticket schema: %w", writeErr), file.Close())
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

func ensureGitignore(root string) (retErr error) {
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
	defer func() {
		if err := file.Close(); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("close project .gitignore: %w", err))
		}
	}()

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

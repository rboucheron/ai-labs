package ticketing

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
)

// Store provides SQLite persistence for one project.
type Store struct {
	db *sql.DB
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

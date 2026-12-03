package ticketing

import (
	"database/sql"
	"errors"
	"fmt"
)

func migrate(db *sql.DB) (err error) {
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("begin schema migration: %w", err)
	}
	defer func() {
		if rollbackErr := tx.Rollback(); rollbackErr != nil && !errors.Is(rollbackErr, sql.ErrTxDone) {
			err = errors.Join(err, fmt.Errorf("rollback schema migration: %w", rollbackErr))
		}
	}()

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

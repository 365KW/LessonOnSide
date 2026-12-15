package db

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"lessononside/losd/internal/auth"
)

//go:embed schema.sql
var schemaSQL string

// SeedPassword is the password of the default teacher account.
const SeedPassword = "los666"

// Open creates the database file if needed, migrates the schema and seeds the
// default school configuration. The returned handle is safe for concurrent use.
func Open(path string) (*sql.DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return nil, err
	}

	slash := filepath.ToSlash(abs)
	if !strings.HasPrefix(slash, "/") {
		slash = "/" + slash
	}
	dsn := "file://" + slash +
		"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)"

	database, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	database.SetMaxOpenConns(4)
	database.SetMaxIdleConns(4)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := database.PingContext(ctx); err != nil {
		database.Close()
		return nil, err
	}
	_ = os.Chmod(abs, 0o600)
	if err := migrate(ctx, database); err != nil {
		database.Close()
		return nil, err
	}
	// Tokens live in the client session only; after a daemon restart nobody
	// can still hold them, so clear them instead of showing stale presence.
	if _, err := database.ExecContext(ctx, `DELETE FROM session`); err != nil {
		database.Close()
		return nil, fmt.Errorf("clear sessions: %w", err)
	}
	if err := seed(ctx, database); err != nil {
		database.Close()
		return nil, err
	}
	return database, nil
}

var migrations = [][]string{
	{
		`UPDATE teacher SET display_name = 'Teacher' WHERE display_name = 'TeacherName'`,
		`UPDATE classroom_state SET lesson_topic = '' WHERE lesson_topic = 'Teaching content placeholder'`,
		`DELETE FROM student
		  WHERE name GLOB 'Student [0-9][0-9]'
		    AND NOT EXISTS (SELECT 1 FROM app_setting WHERE key = 'seed_version')
		    AND id NOT IN (SELECT student_id FROM session WHERE student_id IS NOT NULL)
		    AND id NOT IN (SELECT student_id FROM guide_progress)
		    AND id NOT IN (SELECT student_id FROM guide_assignment WHERE student_id IS NOT NULL)
		    AND id NOT IN (SELECT student_id FROM quiz_result)
		    AND id NOT IN (SELECT student_id FROM quiz_assignment WHERE student_id IS NOT NULL)
		    AND id NOT IN (SELECT student_id FROM message)
		    AND id NOT IN (SELECT student_id FROM mute)
		    AND id NOT IN (SELECT student_id FROM registration_use)
		    AND id NOT IN (SELECT student_id FROM typing_result)
		    AND id NOT IN (SELECT student_id FROM quick_answer)`,
		`INSERT OR IGNORE INTO app_setting(key, value) VALUES ('seed_version', '2')`,
	},
	{
		`ALTER TABLE session ADD COLUMN expires_at TEXT`,
	},
	{
		`ALTER TABLE classroom_state DROP COLUMN lesson_active`,
		`DELETE FROM app_setting WHERE key = 'lesson_started_at'`,
	},
}

func migrate(ctx context.Context, database *sql.DB) error {
	if _, err := database.ExecContext(ctx, schemaSQL); err != nil {
		return fmt.Errorf("migrate schema: %w", err)
	}
	var version int
	if err := database.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(version), 0) FROM schema_version`).Scan(&version); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if version == 0 {
		if _, err := database.ExecContext(ctx, `INSERT INTO schema_version(version) VALUES (1)`); err != nil {
			return fmt.Errorf("record schema version: %w", err)
		}
		version = 1
	}
	for next := version + 1; next <= len(migrations)+1; next++ {
		tx, err := database.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("migration %d: %w", next, err)
		}
		for _, statement := range migrations[next-2] {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				if strings.Contains(err.Error(), "duplicate column name") ||
					(strings.Contains(err.Error(), "no such column") && strings.Contains(statement, "DROP COLUMN")) {
					continue
				}
				tx.Rollback()
				return fmt.Errorf("migration %d: %w", next, err)
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_version(version) VALUES (?)`, next); err != nil {
			tx.Rollback()
			return fmt.Errorf("migration %d: %w", next, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("migration %d: %w", next, err)
		}
	}
	return nil
}

func seed(ctx context.Context, database *sql.DB) error {
	var teachers int
	if err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM teacher`).Scan(&teachers); err != nil {
		return err
	}
	if teachers > 0 {
		return nil
	}

	teacherHash, err := auth.HashPassword(SeedPassword)
	if err != nil {
		return err
	}
	_, err = database.ExecContext(ctx,
		`INSERT INTO teacher(username, display_name, password_hash, role, created_at)
		 VALUES (?, ?, ?, 'teacher', ?)`,
		"teacher", "Teacher", teacherHash, time.Now().UTC().Format(time.RFC3339),
	)
	return err
}

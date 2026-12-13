package db

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"net/url"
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

	dsn := (&url.URL{
		Scheme:   "file",
		Path:     abs,
		RawQuery: "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)",
	}).String()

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
				if strings.Contains(err.Error(), "duplicate column name") {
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

	tx, err := database.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if teachers == 0 {
		teacherHash, err := auth.HashPassword(SeedPassword)
		if err != nil {
			return err
		}
		now := time.Now().UTC().Format(time.RFC3339)
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO teacher(username, display_name, password_hash, role, created_at)
			 VALUES (?, ?, ?, 'teacher', ?)`,
			"teacher", "Teacher", teacherHash, now,
		); err != nil {
			return err
		}

		for seat := 1; seat <= 60; seat++ {
			label := fmt.Sprintf("Machine %02d", seat)
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO machine(seat_no, label) VALUES (?, ?)`, seat, label,
			); err != nil {
				return err
			}
		}

		for _, cls := range []string{"Class 01", "Class 02"} {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO class(grade, name, room, created_at) VALUES ('', ?, '', ?)`,
				cls, now,
			); err != nil {
				return err
			}
		}

		if _, err := tx.ExecContext(ctx,
			`INSERT INTO classroom_state(id, class_id, lesson_topic, lesson_active, updated_at)
			 SELECT 1, id, '', 0, ? FROM class ORDER BY id LIMIT 1`,
			now,
		); err != nil {
			return err
		}
	}

	// Every seat has a computer-name slot; the teacher fills it in seat order.
	for seat := 1; seat <= 60; seat++ {
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO machine_identity(seat_no, hostname) VALUES (?, '')`, seat,
		); err != nil {
			return err
		}
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT OR IGNORE INTO app_setting(key, value) VALUES ('seat_columns', '10')`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT OR IGNORE INTO app_setting(key, value) VALUES ('seat_rows', '6')`); err != nil {
		return err
	}

	return tx.Commit()
}

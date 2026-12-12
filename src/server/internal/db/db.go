package db

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"

	"lessononside/losd/internal/auth"
)

//go:embed schema.sql
var schemaSQL string

// SeedPassword is the password of the default teacher account.
const SeedPassword = "demo"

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
	// Replace values used by earlier builds, without touching custom data.
	if _, err := database.ExecContext(ctx,
		`UPDATE teacher SET display_name = 'Teacher' WHERE display_name = 'TeacherName'`); err != nil {
		database.Close()
		return nil, fmt.Errorf("migrate teacher display name: %w", err)
	}
	if _, err := database.ExecContext(ctx,
		`UPDATE classroom_state SET lesson_topic = '' WHERE lesson_topic = 'Teaching content placeholder'`); err != nil {
		database.Close()
		return nil, fmt.Errorf("migrate lesson topic: %w", err)
	}
	return database, nil
}

func migrate(ctx context.Context, database *sql.DB) error {
	if _, err := database.ExecContext(ctx, schemaSQL); err != nil {
		return fmt.Errorf("migrate schema: %w", err)
	}
	var version int
	err := database.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_version`).Scan(&version)
	if err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if version == 0 {
		if _, err := database.ExecContext(ctx, `INSERT INTO schema_version(version) VALUES (1)`); err != nil {
			return fmt.Errorf("record schema version: %w", err)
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

	// Seat count and layout belong to the classroom, not to a class.
	if _, err := tx.ExecContext(ctx,
		`INSERT OR IGNORE INTO app_setting(key, value) VALUES ('seat_count', '60')`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT OR IGNORE INTO app_setting(key, value) VALUES ('seat_columns', '10')`); err != nil {
		return err
	}

	// Students register themselves with a class enrollment code. Earlier
	// builds pre-filled Student 01..60; remove those placeholders once.
	var version string
	err = tx.QueryRowContext(ctx, `SELECT value FROM app_setting WHERE key = 'seed_version'`).Scan(&version)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if errors.Is(err, sql.ErrNoRows) {
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM student WHERE name GLOB 'Student [0-9][0-9]'`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO app_setting(key, value) VALUES ('seed_version', '2')`); err != nil {
			return err
		}
	}

	return tx.Commit()
}

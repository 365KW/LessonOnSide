package db

import (
	"path/filepath"
	"testing"
)

func TestMigrationsRunOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "losd.db")
	first, err := Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	for _, statement := range []string{
		`DELETE FROM schema_version WHERE version > 1`,
		`DELETE FROM app_setting WHERE key = 'seed_version'`,
		`UPDATE teacher SET display_name = 'TeacherName'`,
		`UPDATE classroom_state SET lesson_topic = 'Teaching content placeholder'`,
		`INSERT INTO student(class_id, seat_no, name, password_hash, created_at)
		 VALUES (1, 60, 'Student 60', 'x', 'now')`,
	} {
		if _, err := first.Exec(statement); err != nil {
			t.Fatalf("prepare legacy state: %v", err)
		}
	}
	first.Close()

	second, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	var (
		name    string
		topic   string
		version int
		stale   int
	)
	if err := second.QueryRow(`SELECT display_name FROM teacher`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if err := second.QueryRow(`SELECT lesson_topic FROM classroom_state`).Scan(&topic); err != nil {
		t.Fatal(err)
	}
	if err := second.QueryRow(`SELECT MAX(version) FROM schema_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err := second.QueryRow(`SELECT COUNT(*) FROM student WHERE name = 'Student 60'`).Scan(&stale); err != nil {
		t.Fatal(err)
	}
	if name != "Teacher" || topic != "" || version != 2 || stale != 0 {
		t.Fatalf("migrated = %q / %q / v%d / placeholders %d", name, topic, version, stale)
	}
	if _, err := second.Exec(`UPDATE teacher SET display_name = 'Custom'`); err != nil {
		t.Fatal(err)
	}
	second.Close()

	third, err := Open(path)
	if err != nil {
		t.Fatalf("reopen again: %v", err)
	}
	defer third.Close()
	if err := third.QueryRow(`SELECT display_name FROM teacher`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "Custom" {
		t.Fatalf("migration reran and overwrote custom data: %q", name)
	}
}

package db

import (
	"path/filepath"
	"testing"
)

func TestOpenSeedsOnlyTeacher(t *testing.T) {
	path := filepath.Join(t.TempDir(), "losd.db")
	database, err := Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer database.Close()

	var teachers, classes, machines, students int
	for _, check := range []struct {
		name  string
		query string
		count *int
	}{
		{"teacher", `SELECT COUNT(*) FROM teacher`, &teachers},
		{"class", `SELECT COUNT(*) FROM class`, &classes},
		{"machine", `SELECT COUNT(*) FROM machine`, &machines},
		{"student", `SELECT COUNT(*) FROM student`, &students},
	} {
		if err := database.QueryRow(check.query).Scan(check.count); err != nil {
			t.Fatalf("count %s: %v", check.name, err)
		}
	}
	if teachers != 1 || classes != 0 || machines != 0 || students != 0 {
		t.Fatalf("seeded teacher=%d class=%d machine=%d student=%d", teachers, classes, machines, students)
	}
}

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
		`INSERT INTO class(grade, name, room, created_at) VALUES ('', 'Legacy Class', '', 'now')`,
		`INSERT INTO classroom_state(id, class_id, lesson_topic, updated_at)
		 VALUES (1, 1, 'Teaching content placeholder', 'now')`,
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
	if name != "Teacher" || topic != "" || version != 4 || stale != 0 {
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

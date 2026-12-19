package api_test

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lessononside/losd/internal/api"
	"lessononside/losd/internal/db"
)

type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func newClient(t *testing.T) *client {
	t.Helper()
	return newClientWithSeed(t, true)
}

func newEmptyClient(t *testing.T) *client {
	t.Helper()
	return newClientWithSeed(t, false)
}

func newClientWithSeed(t *testing.T, seed bool) *client {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "losd.db")
	database, err := db.Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { database.Close() })
	if seed {
		seedTestData(t, database)
	}

	srv := httptest.NewServer(api.New(database, "test", dbPath))
	t.Cleanup(srv.Close)
	return &client{t: t, base: srv.URL, http: srv.Client()}
}

func seedTestData(t *testing.T, database *sql.DB) {
	t.Helper()
	stamp := "2024-01-01T00:00:00Z"
	for _, name := range []string{"Class 01", "Class 02"} {
		if _, err := database.Exec(
			`INSERT INTO class(grade, name, room, created_at) VALUES ('', ?, '', ?)`, name, stamp,
		); err != nil {
			t.Fatalf("seed class: %v", err)
		}
	}
	for seat := 1; seat <= 60; seat++ {
		if _, err := database.Exec(
			`INSERT INTO machine(seat_no, label) VALUES (?, ?)`, seat, fmt.Sprintf("Machine %02d", seat),
		); err != nil {
			t.Fatalf("seed machine: %v", err)
		}
		if _, err := database.Exec(
			`INSERT INTO machine_identity(seat_no, hostname) VALUES (?, '')`, seat,
		); err != nil {
			t.Fatalf("seed machine identity: %v", err)
		}
	}
	if _, err := database.Exec(
		`INSERT INTO classroom_state(id, class_id, lesson_topic, updated_at) VALUES (1, 1, '', ?)`, stamp,
	); err != nil {
		t.Fatalf("seed classroom state: %v", err)
	}
}

func (c *client) do(method, path, token string, body interface{}) (int, jsonObj) {
	c.t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			c.t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.base+path, reader)
	if err != nil {
		c.t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	var payload map[string]json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil && err != io.EOF {
		c.t.Fatalf("decode %s %s: %v", method, path, err)
	}
	return resp.StatusCode, newJSONObj(c.t, payload)
}

func (c *client) loginTeacher() string {
	c.t.Helper()
	code, body := c.do("POST", "/api/auth/login", "", request("role", "teacher", "username", "teacher", "password", "los666"))
	if code != http.StatusOK {
		c.t.Fatalf("teacher login = %d: %v", code, body)
	}
	token := body.str("token")
	if token == "" {
		c.t.Fatalf("teacher login returned no token: %v", body)
	}
	return token
}

func (c *client) studentLogin(class, name, password, hostname, fingerprint string, previous ...string) (int, jsonObj) {
	c.t.Helper()
	return c.do("POST", "/api/auth/login", "", request("role", "student", "class", class, "name", name, "password", password, "hostname", hostname, "fingerprint", fingerprint, "previous", previous))
}

func (c *client) setHostname(teacher string, seat int, hostname string) {
	c.t.Helper()
	status, body := c.do("PUT", fmt.Sprintf("/api/machines/%d", seat), teacher, request("hostname", hostname))
	if status != http.StatusOK {
		c.t.Fatalf("set hostname seat %d = %d: %v", seat, status, body)
	}
}

func (c *client) createCode(teacher string) string {
	c.t.Helper()
	code, body := c.do("POST", "/api/codes", teacher, request("ttlMinutes", 15))
	if code != http.StatusOK {
		c.t.Fatalf("create code = %d: %v", code, body)
	}
	value := body.str("code")
	if value == "" {
		c.t.Fatalf("create code returned no code: %v", body)
	}
	return value
}

func (c *client) register(code, name, password, hostname, fingerprint string) (int, jsonObj) {
	c.t.Helper()
	return c.do("POST", "/api/auth/register", "", request("code", code, "name", name, "password", password, "hostname", hostname, "fingerprint", fingerprint))
}

func (c *client) registerOK(teacher, name, password string, seat int) (string, jsonObj) {
	c.t.Helper()
	hostname := fmt.Sprintf("PC-%02d", seat)
	fingerprint := fmt.Sprintf("fp-%02d", seat)
	c.setHostname(teacher, seat, hostname)
	enroll := c.createCode(teacher)
	status, body := c.register(enroll, name, password, hostname, fingerprint)
	if status != http.StatusOK {
		c.t.Fatalf("register %s = %d: %v", name, status, body)
	}
	token := body.str("token")
	if token == "" {
		c.t.Fatalf("register %s returned no token: %v", name, body)
	}
	return token, body
}

func errorCode(body jsonObj) string {
	if !body.has("error") {
		return ""
	}
	return body.obj("error").str("code")
}

func TestHealth(t *testing.T) {
	c := newClient(t)
	code, body := c.do("GET", "/api/health", "", nil)
	if code != http.StatusOK {
		t.Fatalf("health = %d: %v", code, body)
	}
	if body.str("status") != "ok" {
		t.Fatalf("status = %v", body.str("status"))
	}

	code, body = c.do("GET", "/api/status", "", nil)
	if code != http.StatusOK {
		t.Fatalf("status = %d: %v", code, body)
	}
	if body.obj("class").str("name") != "Class 01" {
		t.Fatalf("public status = %v", body)
	}
}

func TestEmptyInitialDatabase(t *testing.T) {
	c := newEmptyClient(t)
	teacher := c.loginTeacher()

	code, body := c.do("GET", "/api/classroom", teacher, nil)
	if code != http.StatusOK {
		t.Fatalf("empty classroom = %d: %v", code, body)
	}
	if class := body.obj("class"); class.num("id") != float64(0) {
		t.Fatalf("empty class = %v", class)
	}

	code, body = c.do("POST", "/api/classes", teacher, request("name", "My Class"))
	if code != http.StatusOK {
		t.Fatalf("create class = %d: %v", code, body)
	}

	code, body = c.do("PUT", "/api/classroom", teacher, request("seatRows", 2, "seatColumns", 3))
	if code != http.StatusOK || body.num("seatCount") != float64(6) {
		t.Fatalf("seat layout = %d: %v", code, body)
	}
	if seats := body.array("seats"); len(seats) != 6 {
		t.Fatalf("seats = %d", len(seats))
	}

	code, body = c.do("PUT", "/api/machines/3", teacher, request("hostname", "PC-03"))
	if code != http.StatusOK {
		t.Fatalf("set hostname = %d: %v", code, body)
	}
	code, body = c.do("GET", "/api/machines", teacher, nil)
	if code != http.StatusOK || body.arrayLen("machines") != 6 {
		t.Fatalf("machines = %d: %v", code, body.value("machines"))
	}
}

func TestRegistrationCodes(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()

	c.setHostname(teacher, 10, "PC-10")
	enroll := c.createCode(teacher)
	status, body := c.register(enroll, "New Student", "secret123", "PC-10", "fp-10")
	if status != http.StatusOK {
		t.Fatalf("register = %d: %v", status, body)
	}
	user := body.obj("user")
	if user.str("name") != "New Student" || user.num("seat") != float64(10) || user.str("machine") != "Machine 10" {
		t.Fatalf("registered user = %v", user)
	}

	status, body = c.do("GET", "/api/students", teacher, nil)
	if status != http.StatusOK {
		t.Fatalf("list students = %d: %v", status, body)
	}
	roster := body.objects("students")
	if len(roster) != 1 {
		t.Fatalf("student roster = %v", roster)
	}
	firstStudent := roster[0]
	studentID := firstStudent.integer("id")
	status, body = c.do("PUT", fmt.Sprintf("/api/students/%d", studentID), teacher, request("name", "Reviewed Student"))
	if status != http.StatusOK {
		t.Fatalf("rename student = %d: %v", status, body)
	}
	status, body = c.do("GET", "/api/students", teacher, nil)
	if roster := body.objects("students"); roster[0].str("name") != "Reviewed Student" {
		t.Fatalf("renamed roster = %v", roster)
	}

	status, body = c.register(enroll, "Other Student", "secret123", "PC-10", "fp-10")
	if status != http.StatusConflict || errorCode(body) != "code_used_on_machine" {
		t.Fatalf("same code on same machine = %d / %s", status, errorCode(body))
	}
	secondCode := c.createCode(teacher)
	status, body = c.register(secondCode, "Other Student", "secret123", "PC-10", "fp-10")
	if status != http.StatusConflict || errorCode(body) != "seat_registered" {
		t.Fatalf("duplicate machine = %d / %s", status, errorCode(body))
	}

	status, body = c.register(enroll, "Other Student", "secret123", "PC-10", "fp-other")
	if status != http.StatusConflict || errorCode(body) != "fingerprint_mismatch" {
		t.Fatalf("changed fingerprint = %d / %s", status, errorCode(body))
	}

	c.setHostname(teacher, 11, "PC-11")
	status, body = c.register(enroll, "Clone Student", "secret123", "PC-11", "fp-10")
	if status != http.StatusConflict || errorCode(body) != "fingerprint_conflict" {
		t.Fatalf("cloned fingerprint = %d / %s", status, errorCode(body))
	}

	status, body = c.register(enroll, "Reviewed Student", "secret123", "PC-11", "fp-11")
	if status != http.StatusConflict || errorCode(body) != "name_taken" {
		t.Fatalf("duplicate name = %d / %s", status, errorCode(body))
	}

	c.setHostname(teacher, 12, "PC-12")
	status, body = c.do("PUT", "/api/machines/10", teacher, request("hostname", "PC-12"))
	if status != http.StatusConflict || errorCode(body) != "hostname_taken" {
		t.Fatalf("duplicate hostname = %d / %s", status, errorCode(body))
	}

	status, body = c.register("NOPE1234", "Third Student", "secret123", "PC-12", "fp-12")
	if status != http.StatusUnauthorized || errorCode(body) != "invalid_code" {
		t.Fatalf("invalid code = %d / %s", status, errorCode(body))
	}

	status, body = c.do("POST", "/api/codes", teacher, request("ttlMinutes", 5))
	if status != http.StatusOK {
		t.Fatalf("create revocable code = %d: %v", status, body)
	}
	revokedID := body.integer("id")
	revokedCode := body.str("code")
	status, body = c.do("POST", fmt.Sprintf("/api/codes/%d/revoke", revokedID), teacher, nil)
	if status != http.StatusOK {
		t.Fatalf("revoke code = %d: %v", status, body)
	}
	status, body = c.register(revokedCode, "Revoked Student", "secret123", "PC-12", "fp-12")
	if status != http.StatusUnauthorized || errorCode(body) != "invalid_code" {
		t.Fatalf("revoked code = %d / %s", status, errorCode(body))
	}

	status, body = c.register(enroll, "Short", "abc", "PC-12", "fp-12")
	if status != http.StatusBadRequest || errorCode(body) != "weak_password" {
		t.Fatalf("weak password = %d / %s", status, errorCode(body))
	}

	status, body = c.register(enroll, "No Computer", "secret123", "UNKNOWN-PC", "fp-unknown")
	if status != http.StatusConflict || errorCode(body) != "machine_not_enrolled" {
		t.Fatalf("unknown computer = %d / %s", status, errorCode(body))
	}

	// A known old fingerprint in the local history authorizes a hardware change.
	status, body = c.studentLogin("", "Reviewed Student", "secret123", "PC-10", "fp-auto", "fp-10")
	if status != http.StatusOK {
		t.Fatalf("known hardware change = %d / %s", status, errorCode(body))
	}
	status, body = c.studentLogin("", "Reviewed Student", "secret123", "PC-10", "fp-auto")
	if status != http.StatusOK {
		t.Fatalf("auto-updated fingerprint should be accepted = %d / %s", status, errorCode(body))
	}
	status, body = c.studentLogin("", "Reviewed Student", "secret123", "PC-10", "fp-10")
	if status != http.StatusConflict || errorCode(body) != "fingerprint_mismatch" {
		t.Fatalf("old fingerprint should be stale = %d / %s", status, errorCode(body))
	}

	// Teacher reset allows a replacement machine without local history.
	status, body = c.do("POST", "/api/machines/10/fingerprint/reset", teacher, nil)
	if status != http.StatusOK {
		t.Fatalf("reset fingerprint = %d: %v", status, body)
	}
	status, body = c.studentLogin("", "Reviewed Student", "secret123", "PC-10", "fp-replaced")
	if status != http.StatusOK {
		t.Fatalf("replaced machine should enroll after reset: %d / %s", status, errorCode(body))
	}

	// A code belongs to the class that was current when it was created.
	if code, body := c.do("PUT", "/api/classroom", teacher, request("className", "Class 02")); code != http.StatusOK {
		t.Fatalf("switch class = %d: %v", code, body)
	}
	c.setHostname(teacher, 14, "PC-14")
	status, body = c.register(enroll, "Late Student", "secret123", "PC-14", "fp-14")
	if status != http.StatusConflict || errorCode(body) != "wrong_class" {
		t.Fatalf("stale class code = %d / %s", status, errorCode(body))
	}

}

func TestClassroomLoginFlow(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()

	code, body := c.do("GET", "/api/classroom", teacher, nil)
	if code != http.StatusOK {
		t.Fatalf("classroom = %d: %v", code, body)
	}
	class := body.obj("class")
	if class.str("name") != "Class 01" {
		t.Fatalf("default class = %v", class.str("name"))
	}
	seats := body.objects("seats")
	if len(seats) != 60 {
		t.Fatalf("seats = %d", len(seats))
	}
	if hostname := seats[0]; hostname.has("hostname") && hostname.str("hostname") != "" {
		t.Fatalf("machine roster should start empty")
	}

	// Self-registration creates the account; the same machine cannot be
	// registered twice.
	studentToken, _ := c.registerOK(teacher, "Student 01", "demo1234", 1)
	_, body = c.do("GET", "/api/classroom", teacher, nil)
	firstClass := body.objects("classes")[0]
	if firstClass.has("seatCount") {
		t.Fatalf("class must not include seatCount: %v", firstClass)
	}
	if rosterMap := firstClass.obj("students"); rosterMap.fieldCount() != 1 {
		t.Fatalf("class students = %v", rosterMap)
	}
	if code, _ := c.do("POST", "/api/auth/logout", studentToken, nil); code != http.StatusOK {
		t.Fatalf("logout after register = %d", code)
	}
	c.setHostname(teacher, 2, "PC-02")

	code, body = c.studentLogin("Class 01", "Student 01", "demo1234", "PC-01", "fp-01")
	if code != http.StatusOK {
		t.Fatalf("login = %d: %v", code, body)
	}

	// The client no longer sends a class; the server uses the current one.
	code, body = c.studentLogin("", "Student 01", "demo1234", "PC-01", "fp-01")
	if code != http.StatusOK {
		t.Fatalf("login without class = %d: %v", code, body)
	}

	code, body = c.studentLogin("Class 02", "Student 01", "demo1234", "PC-01", "fp-01")
	if code != http.StatusConflict || errorCode(body) != "wrong_class" {
		t.Fatalf("wrong class login = %d / %s", code, errorCode(body))
	}

	code, body = c.studentLogin("Class 01", "Student 01", "wrong", "PC-01", "fp-01")
	if code != http.StatusUnauthorized {
		t.Fatalf("wrong password = %d: %v", code, body)
	}

	code, body = c.studentLogin("Class 01", "Student 01", "demo1234", "PC-01", "fp-other")
	if code != http.StatusConflict || errorCode(body) != "fingerprint_mismatch" {
		t.Fatalf("fingerprint mismatch = %d / %s", code, errorCode(body))
	}

	code, body = c.studentLogin("Class 01", "Student 01", "demo1234", "PC-02", "fp-02")
	if code != http.StatusOK {
		t.Fatalf("login from another machine = %d / %s", code, errorCode(body))
	}
	_, snap := c.do("GET", "/api/classroom", teacher, nil)
	dynamicPresence := snap.objects("presence")
	if len(dynamicPresence) != 1 || dynamicPresence[0].num("seat") != float64(2) {
		t.Fatalf("presence should follow the machine seat: %v", snap.value("presence"))
	}

	code, body = c.do("POST", "/api/auth/login", "", request("role", "student", "class", "Class 01", "name", "Student 01", "password", "demo1234", "seat", 5, "hostname", "PC-01", "fingerprint", "fp-01"))
	if code != http.StatusOK {
		t.Fatalf("login with stale seat = %d / %s", code, errorCode(body))
	}

	code, body = c.studentLogin("Class 01", "Student 01", "demo1234", "PC-01", "fp-01")
	if code != http.StatusOK {
		t.Fatalf("student login = %d: %v", code, body)
	}
	studentToken = body.str("token")
	user := body.obj("user")
	if user.num("seat") != float64(1) || user.str("machine") != "Machine 01" {
		t.Fatalf("student echo = %v", user)
	}
	if user.str("className") != "Class 01" || user.str("loginTime") == "" {
		t.Fatalf("student echo missing class/time: %v", user)
	}

	code, body = c.do("GET", "/api/classroom", teacher, nil)
	presence := body.objects("presence")
	if code != http.StatusOK || len(presence) != 1 {
		t.Fatalf("presence = %d: %v", code, body)
	}
	first := presence[0]
	checks := []struct {
		key  string
		want string
	}{
		{"studentName", "Student 01"},
		{"machine", "Machine 01"},
		{"occupiedBy", "Student 01"},
	}
	for _, check := range checks {
		if got := first.str(check.key); got != check.want {
			t.Fatalf("presence.%s = %v, want %v", check.key, got, check.want)
		}
	}
	if got := first.integer("seat"); got != 1 {
		t.Fatalf("presence.seat = %v, want 1", got)
	}

	code, body = c.do("GET", "/api/classroom", studentToken, nil)
	if code != http.StatusOK {
		t.Fatalf("student classroom = %d: %v", code, body)
	}
	self := body.obj("self")
	if self.str("machine") != "Machine 01" || self.boolean("signedIn") != true {
		t.Fatalf("student self = %v", self)
	}
	if body.has("presence") {
		t.Fatalf("student must not receive the class presence list")
	}

	code, _ = c.do("POST", "/api/auth/logout", studentToken, nil)
	if code != http.StatusOK {
		t.Fatalf("logout = %d", code)
	}
	_, body = c.do("GET", "/api/classroom", teacher, nil)
	if body.has("presence") && body.arrayLen("presence") != 0 {
		t.Fatalf("presence should be empty after logout")
	}

	// Switching class reloads the roster.
	code, body = c.do("PUT", "/api/classroom", teacher, request("className", "Class 02", "lessonTopic", "Typing"))
	if code != http.StatusOK {
		t.Fatalf("switch class = %d: %v", code, body)
	}
	if body.obj("class").str("name") != "Class 02" {
		t.Fatalf("class switch result = %v", body)
	}
	if body.str("lessonTopic") != "Typing" {
		t.Fatalf("topic = %v", body.str("lessonTopic"))
	}

	// The old class token no longer works after a class switch.
	code, body = c.do("GET", "/api/classroom", studentToken, nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("old class token = %d: %v", code, body)
	}

	classTwoToken, _ := c.registerOK(teacher, "Student 01", "demo1234", 5)

	code, body = c.studentLogin("Class 02", "Student 01", "demo1234", "PC-05", "fp-05")
	if code != http.StatusOK {
		t.Fatalf("new class login = %d: %v", code, body)
	}

	code, body = c.studentLogin("Class 02", "Student 01", "demo1234", "PC-05", "fp-05")
	if code != http.StatusOK {
		t.Fatalf("class 02 login = %d: %v", code, body)
	}
	rotatedToken := body.str("token")

	// Signing in again rotates the token; the old one stops working.
	code, _ = c.studentLogin("Class 02", "Student 01", "demo1234", "PC-05", "fp-05")
	if code != http.StatusOK {
		t.Fatalf("re-login = %d", code)
	}
	code, body = c.do("GET", "/api/classroom", rotatedToken, nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("old student token = %d: %v", code, body)
	}

	// The registration session must not survive when the account logs in.
	code, body = c.do("GET", "/api/classroom", classTwoToken, nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("registration session = %d: %v", code, body)
	}
}

func TestCreateClass(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()

	code, body := c.do("POST", "/api/classes", teacher, request("name", "Class 03", "grade", "Grade 7", "room", "Lab 2"))
	if code != http.StatusOK {
		t.Fatalf("create class = %d: %v", code, body)
	}
	if body.str("name") != "Class 03" || body.str("room") != "Lab 2" {
		t.Fatalf("created class = %v", body)
	}

	code, body = c.do("POST", "/api/classes", teacher, request("name", "class 03"))
	if code != http.StatusConflict || errorCode(body) != "class_exists" {
		t.Fatalf("duplicate class = %d / %s", code, errorCode(body))
	}

	code, body = c.do("POST", "/api/classes", teacher, request("name", ""))
	if code != http.StatusBadRequest || errorCode(body) != "invalid_name" {
		t.Fatalf("empty class name = %d / %s", code, errorCode(body))
	}

	code, body = c.do("GET", "/api/classroom", teacher, nil)
	if code != http.StatusOK || body.arrayLen("classes") != 3 {
		t.Fatalf("classes = %d: %v", code, body.value("classes"))
	}
	if body.num("seatCount") != float64(60) {
		t.Fatalf("default seat count = %v", body.num("seatCount"))
	}

	code, body = c.do("PUT", "/api/classroom", teacher, request("seatRows", 4, "seatColumns", 10))
	if code != http.StatusOK || body.num("seatCount") != float64(40) {
		t.Fatalf("seat layout = %d: %v", code, body)
	}
	if seats := body.array("seats"); len(seats) != 40 {
		t.Fatalf("seats after update = %d", len(seats))
	}
	code, body = c.do("PUT", "/api/classroom", teacher, request("seatRows", 7, "seatColumns", 10))
	if code != http.StatusBadRequest || errorCode(body) != "invalid_seat_layout" {
		t.Fatalf("too many seats = %d / %s", code, errorCode(body))
	}
	code, body = c.do("PUT", "/api/classroom", teacher, request("seatRows", 31))
	if code != http.StatusBadRequest || errorCode(body) != "invalid_seat_rows" {
		t.Fatalf("bad seat rows = %d / %s", code, errorCode(body))
	}
	code, body = c.do("PUT", "/api/classroom", teacher, request("seatRows", 6, "seatColumns", 10))
	if code != http.StatusOK || body.num("seatCount") != float64(60) {
		t.Fatalf("restore seat layout = %d: %v", code, body)
	}

	code, body = c.do("PUT", "/api/classes/3", teacher, request("name", "Class 03B", "grade", "Grade 8", "room", "Lab 3"))
	if code != http.StatusOK {
		t.Fatalf("update class = %d: %v", code, body)
	}
	if body.str("name") != "Class 03B" || body.str("room") != "Lab 3" || body.str("grade") != "Grade 8" {
		t.Fatalf("updated class = %v", body)
	}

	code, body = c.do("PUT", "/api/classes/3", teacher, request("name", "Class 02"))
	if code != http.StatusConflict || errorCode(body) != "class_exists" {
		t.Fatalf("duplicate class name = %d / %s", code, errorCode(body))
	}

	code, body = c.do("PUT", "/api/classes/3", teacher, request("name", ""))
	if code != http.StatusBadRequest || errorCode(body) != "invalid_name" {
		t.Fatalf("empty class name = %d / %s", code, errorCode(body))
	}

	code, body = c.do("PUT", "/api/classes/99", teacher, request("name", "Missing"))
	if code != http.StatusNotFound || errorCode(body) != "class_not_found" {
		t.Fatalf("missing class = %d / %s", code, errorCode(body))
	}

	code, body = c.do("GET", "/api/machines", teacher, nil)
	if code != http.StatusOK || body.arrayLen("machines") != 60 {
		t.Fatalf("machines = %d: %v", code, body.value("machines"))
	}

	code, body = c.do("POST", "/api/classes", "", request("name", "Class 05"))
	if code != http.StatusUnauthorized {
		t.Fatalf("anonymous create class = %d: %v", code, body)
	}
}

func TestGuideFlow(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()

	blocks := `[
		{"kind":"text","title":"Intro","body":"Read this first."},
		{"kind":"fill","prompt":"Plants use ___ to make food.","answer":"photosynthesis"},
		{"kind":"choice","prompt":"Pick one","options":["Wrong","Right"],"correct":1}
	]`
	code, body := c.do("POST", "/api/guides", teacher, request("title", "Guide 01", "blocks", json.RawMessage(blocks)))
	if code != http.StatusOK {
		t.Fatalf("create guide = %d: %v", code, body)
	}
	guideID := body.integer("id")

	code, body = c.do("POST", "/api/guides", teacher, request("title", "Bad", "blocks", json.RawMessage(`[{"kind":"nope"}]`)))
	if code != http.StatusBadRequest || errorCode(body) != "invalid_blocks" {
		t.Fatalf("invalid blocks = %d / %s", code, errorCode(body))
	}

	code, body = c.do("POST", fmt.Sprintf("/api/guides/%d/publish", guideID), teacher, request())
	if code != http.StatusOK {
		t.Fatalf("publish guide = %d: %v", code, body)
	}

	code, body = c.do("PUT", fmt.Sprintf("/api/guides/%d", guideID), teacher, request("title", "Guide 01 edited", "blocks", json.RawMessage(blocks)))
	if code != http.StatusConflict || errorCode(body) != "guide_locked" {
		t.Fatalf("edit archived = %d / %s", code, errorCode(body))
	}

	code, body = c.do("POST", fmt.Sprintf("/api/guides/%d/clone", guideID), teacher, nil)
	if code != http.StatusOK || body.str("status") != "draft" {
		t.Fatalf("clone guide = %d: %v", code, body)
	}

	studentToken, _ := c.registerOK(teacher, "Guide Student", "demo1234", 3)

	code, body = c.do("GET", "/api/guides", studentToken, nil)
	if code != http.StatusOK || body.arrayLen("guides") != 1 {
		t.Fatalf("student guides = %d: %v", code, body)
	}
	assignmentID := body.objects("guides")[0].integer("id")

	code, body = c.do("GET", fmt.Sprintf("/api/guides/assignments/%d", assignmentID), studentToken, nil)
	if code != http.StatusOK {
		t.Fatalf("assignment detail = %d: %v", code, body)
	}
	firstBlock := body.objects("blocks")[1]
	if firstBlock.has("answer") {
		t.Fatalf("answer leaked to student: %v", firstBlock)
	}
	choiceBlock := body.objects("blocks")[2]
	if choiceBlock.has("correct") {
		t.Fatalf("correct leaked to student: %v", choiceBlock)
	}

	code, body = c.do("POST", fmt.Sprintf("/api/guides/assignments/%d/answer", assignmentID), studentToken, request("blockIndex", 0, "answer", "ok"))
	if code != http.StatusOK || body.boolean("correct") != true || body.num("blockIndex") != float64(1) {
		t.Fatalf("answer text = %d: %v", code, body)
	}
	code, body = c.do("POST", fmt.Sprintf("/api/guides/assignments/%d/answer", assignmentID), studentToken, request("blockIndex", 1, "answer", "wrong"))
	if code != http.StatusOK || body.boolean("correct") != false || body.num("blockIndex") != float64(1) {
		t.Fatalf("answer wrong = %d: %v", code, body)
	}
	code, body = c.do("POST", fmt.Sprintf("/api/guides/assignments/%d/answer", assignmentID), studentToken, request("blockIndex", 1, "answer", "photosynthesis"))
	if code != http.StatusOK || body.boolean("correct") != true || body.num("blockIndex") != float64(2) {
		t.Fatalf("answer fill = %d: %v", code, body)
	}
	code, body = c.do("POST", fmt.Sprintf("/api/guides/assignments/%d/answer", assignmentID), studentToken, request("blockIndex", 2, "answer", 1))
	if code != http.StatusOK || body.boolean("correct") != true || body.boolean("completed") != true {
		t.Fatalf("answer choice = %d: %v", code, body)
	}

	code, body = c.do("POST", fmt.Sprintf("/api/guides/assignments/%d/submit", assignmentID), studentToken, nil)
	if code != http.StatusOK {
		t.Fatalf("submit guide = %d: %v", code, body)
	}
	code, body = c.do("GET", "/api/guides", studentToken, nil)
	item := body.objects("guides")[0]
	if item.boolean("completed") != true || item.str("submittedAt") == "" {
		t.Fatalf("submitted guide = %v", item)
	}

	code, body = c.do("GET", "/api/guides/assignments/999", studentToken, nil)
	if code != http.StatusNotFound {
		t.Fatalf("missing assignment = %d: %v", code, body)
	}

	code, body = c.do("GET", fmt.Sprintf("/api/guides/results/%d", guideID), teacher, nil)
	if code != http.StatusOK || body.arrayLen("results") != 1 {
		t.Fatalf("guide results = %d: %v", code, body)
	}
	if row := body.objects("results")[0]; row.str("submittedAt") == "" || row.boolean("completed") != true {
		t.Fatalf("guide result row = %v", row)
	}
	if code, _ := c.do("GET", fmt.Sprintf("/api/guides/results/%d", guideID), studentToken, nil); code != http.StatusForbidden {
		t.Fatalf("student guide results = %d", code)
	}
}

func TestQuizFlow(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()

	modules := `[
		{"kind":"choice","title":"Pick","options":["A","B"],"correct":1},
		{"kind":"fill","title":"Word","answer":"hello"},
		{"kind":"fill","title":"Digits","pattern":"^[0-9]{3}$"},
		{"kind":"judge","title":"True?","correct":true}
	]`
	code, body := c.do("POST", "/api/quizzes", teacher, request("title", "Quiz 01", "modules", json.RawMessage(modules)))
	if code != http.StatusOK {
		t.Fatalf("create quiz = %d: %v", code, body)
	}
	quizID := body.integer("id")

	code, body = c.do("POST", "/api/quizzes", teacher, request("title", "Bad", "modules", json.RawMessage(`[{"kind":"fill","pattern":"["}]`)))
	if code != http.StatusBadRequest || errorCode(body) != "invalid_modules" {
		t.Fatalf("invalid modules = %d / %s", code, errorCode(body))
	}

	code, body = c.do("POST", fmt.Sprintf("/api/quizzes/%d/publish", quizID), teacher, request())
	if code != http.StatusOK {
		t.Fatalf("publish quiz = %d: %v", code, body)
	}

	studentToken, _ := c.registerOK(teacher, "Quiz Student", "demo1234", 4)

	code, body = c.do("GET", "/api/quizzes", studentToken, nil)
	if code != http.StatusOK || body.arrayLen("quizzes") != 1 {
		t.Fatalf("student quizzes = %d: %v", code, body)
	}
	assignmentID := body.objects("quizzes")[0].integer("id")

	code, body = c.do("GET", fmt.Sprintf("/api/quizzes/assignments/%d", assignmentID), studentToken, nil)
	if code != http.StatusOK {
		t.Fatalf("quiz detail = %d: %v", code, body)
	}
	fill := body.objects("modules")[1]
	if fill.has("answer") {
		t.Fatalf("answer leaked: %v", fill)
	}
	regexFill := body.objects("modules")[2]
	if regexFill.has("pattern") {
		t.Fatalf("pattern leaked: %v", regexFill)
	}

	code, body = c.do("POST", fmt.Sprintf("/api/quizzes/assignments/%d/progress", assignmentID), studentToken,
		request("answers", "not-an-object"))
	if code != http.StatusBadRequest || errorCode(body) != "invalid_answers" {
		t.Fatalf("invalid answers = %d / %s", code, errorCode(body))
	}

	answers := request("0", 1, "1", "HELLO", "2", "123", "3", false)
	code, body = c.do("POST", fmt.Sprintf("/api/quizzes/assignments/%d/progress", assignmentID), studentToken,
		request("answers", answers))
	if code != http.StatusOK {
		t.Fatalf("save answers = %d: %v", code, body)
	}

	code, body = c.do("POST", fmt.Sprintf("/api/quizzes/assignments/%d/submit", assignmentID), studentToken, nil)
	if code != http.StatusOK || body.num("score") != float64(75) || body.num("correct") != float64(3) {
		t.Fatalf("submit quiz = %d: %v", code, body)
	}

	code, body = c.do("GET", "/api/quizzes", studentToken, nil)
	item := body.objects("quizzes")[0]
	if item.num("score") != float64(75) || item.str("submittedAt") == "" {
		t.Fatalf("submitted quiz = %v", item)
	}

	code, body = c.do("POST", fmt.Sprintf("/api/quizzes/assignments/%d/progress", assignmentID), studentToken,
		request("answers", request("0", 0)))
	if code != http.StatusConflict || errorCode(body) != "quiz_submitted" {
		t.Fatalf("progress after submit = %d / %s", code, errorCode(body))
	}

	code, body = c.do("GET", fmt.Sprintf("/api/quizzes/results/%d", quizID), teacher, nil)
	if code != http.StatusOK || body.arrayLen("results") != 1 {
		t.Fatalf("quiz results = %d: %v", code, body)
	}
	if row := body.objects("results")[0]; row.num("score") != float64(75) || row.str("submittedAt") == "" {
		t.Fatalf("quiz result row = %v", row)
	}
	if code, _ := c.do("GET", fmt.Sprintf("/api/quizzes/results/%d", quizID), studentToken, nil); code != http.StatusForbidden {
		t.Fatalf("student quiz results = %d", code)
	}
}

func TestTypingFlow(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()

	code, body := c.do("POST", "/api/typing/articles", teacher, request("title", "Article 01", "body", "hello world", "language", "en"))
	if code != http.StatusOK {
		t.Fatalf("create article = %d: %v", code, body)
	}
	articleID := body.integer("id")

	code, body = c.do("POST", "/api/typing/sessions", teacher, request("articleId", articleID, "mode", "fixed", "durationMinutes", 5))
	if code != http.StatusOK {
		t.Fatalf("start typing = %d: %v", code, body)
	}
	sessionID := body.integer("id")

	studentToken, _ := c.registerOK(teacher, "Typing Student", "demo1234", 6)
	code, body = c.do("GET", "/api/typing/articles", studentToken, nil)
	if code != http.StatusOK || body.arrayLen("articles") != 1 {
		t.Fatalf("student articles = %d: %v", code, body)
	}
	code, body = c.do("GET", "/api/typing", studentToken, nil)
	if code != http.StatusOK || body.boolean("active") != true {
		t.Fatalf("current typing = %d: %v", code, body)
	}
	if body.obj("article").str("title") != "Article 01" {
		t.Fatalf("typing article = %v", body.value("article"))
	}

	code, body = c.do("POST", "/api/typing/results", studentToken, request("sessionId", sessionID, "text", "hello world"))
	firstWPM := body.num("wpm")
	if code != http.StatusOK || firstWPM <= 0 {
		t.Fatalf("save result = %d: %v", code, body)
	}
	code, body = c.do("POST", "/api/typing/results", studentToken, request("sessionId", sessionID, "text", "hello world", "correct", 999))
	if code != http.StatusBadRequest || errorCode(body) != "invalid_json" {
		t.Fatalf("client-reported score was accepted = %d / %s", code, errorCode(body))
	}

	code, body = c.do("GET", fmt.Sprintf("/api/typing/sessions/%d/results", sessionID), teacher, nil)
	results := body.objects("results")
	if code != http.StatusOK || len(results) != 1 || results[0].num("correct") != float64(11) {
		t.Fatalf("typing results = %d: %v", code, body)
	}
	if results[0].num("elapsedMs") < 1000 {
		t.Fatalf("elapsed time was not measured on the server: %v", results[0])
	}

	code, body = c.do("POST", "/api/typing/results", studentToken, request("sessionId", sessionID, "text", "hello world"))
	if code != http.StatusOK || body.num("wpm") != firstWPM {
		t.Fatalf("resubmitted result overwrote the first one = %d: %v", code, body)
	}

	// A student who never submits must still appear in the records.
	c.registerOK(teacher, "Silent Student", "demo1234", 8)
	code, body = c.do("GET", fmt.Sprintf("/api/typing/sessions/%d/results", sessionID), teacher, nil)
	results = body.objects("results")
	if code != http.StatusOK || len(results) != 2 {
		t.Fatalf("typing results with unstarted student = %d: %v", code, body)
	}
	unstarted := results[1]
	if unstarted.str("studentName") != "Silent Student" || unstarted.boolean("submitted") != false {
		t.Fatalf("unstarted student row = %v", unstarted)
	}
	if results[0].boolean("submitted") != true {
		t.Fatalf("submitted student row = %v", results[0])
	}

	code, body = c.do("PUT", fmt.Sprintf("/api/typing/sessions/%d/allow", sessionID), teacher, request("allowed", false))
	if code != http.StatusOK {
		t.Fatalf("lock typing = %d: %v", code, body)
	}
	code, body = c.do("GET", "/api/typing", studentToken, nil)
	if body.obj("session").boolean("allowed") != false {
		t.Fatalf("locked session = %v", body.value("session"))
	}

	code, body = c.do("POST", "/api/typing/results", studentToken, request("sessionId", sessionID, "text", "hello world"))
	if code != http.StatusForbidden || errorCode(body) != "typing_locked" {
		t.Fatalf("result while locked = %d / %s", code, errorCode(body))
	}

	code, body = c.do("POST", fmt.Sprintf("/api/typing/sessions/%d/stop", sessionID), teacher, nil)
	if code != http.StatusOK {
		t.Fatalf("stop typing = %d: %v", code, body)
	}

	code, body = c.do("GET", "/api/typing", studentToken, nil)
	if body.boolean("active") != false {
		t.Fatalf("stopped session = %v", body)
	}
}

func TestFreeTypingFlow(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()

	code, body := c.do("POST", "/api/typing/sessions", teacher, request("mode", "free", "durationMinutes", 5))
	if code != http.StatusOK {
		t.Fatalf("start free typing = %d: %v", code, body)
	}
	sessionID := body.integer("id")

	studentToken, _ := c.registerOK(teacher, "Free Typing Student", "demo1234", 7)
	code, body = c.do("GET", "/api/typing", studentToken, nil)
	if code != http.StatusOK || body.boolean("active") != true {
		t.Fatalf("current free typing = %d: %v", code, body)
	}
	if body.obj("session").str("mode") != "free" {
		t.Fatalf("free session = %v", body.value("session"))
	}

	code, body = c.do("POST", "/api/typing/results", studentToken, request("sessionId", sessionID, "text", "abc"))
	if code != http.StatusOK {
		t.Fatalf("save free result = %d: %v", code, body)
	}
	code, body = c.do("POST", "/api/typing/results", studentToken, request("sessionId", sessionID, "text", "abcdef"))
	if code != http.StatusOK {
		t.Fatalf("update free result = %d: %v", code, body)
	}

	code, body = c.do("GET", fmt.Sprintf("/api/typing/sessions/%d/results", sessionID), teacher, nil)
	results := body.objects("results")
	if code != http.StatusOK || len(results) != 1 || results[0].num("correct") != float64(6) {
		t.Fatalf("free typing results = %d: %v", code, body)
	}

	if code, body := c.do("POST", fmt.Sprintf("/api/typing/sessions/%d/stop", sessionID), teacher, nil); code != http.StatusOK {
		t.Fatalf("stop free typing = %d: %v", code, body)
	}
}

func TestFreeArticleTypingFlow(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()

	code, body := c.do("POST", "/api/typing/articles", teacher, request("title", "Pick Me", "body", "abcde", "language", "en"))
	if code != http.StatusOK {
		t.Fatalf("create article = %d: %v", code, body)
	}
	articleID := body.integer("id")

	code, body = c.do("POST", "/api/typing/sessions", teacher, request("mode", "article", "durationMinutes", 5))
	if code != http.StatusOK {
		t.Fatalf("start free article typing = %d: %v", code, body)
	}
	sessionID := body.integer("id")

	studentToken, _ := c.registerOK(teacher, "Free Article Student", "demo1234", 7)
	code, body = c.do("GET", "/api/typing", studentToken, nil)
	if code != http.StatusOK || body.boolean("active") != true {
		t.Fatalf("current free article typing = %d: %v", code, body)
	}
	if body.obj("session").str("mode") != "article" {
		t.Fatalf("free article session = %v", body.value("session"))
	}
	if body.arrayLen("articles") != 1 {
		t.Fatalf("free article library = %v", body.value("articles"))
	}

	// The chosen article is required: there is no fixed article to fall back on.
	code, body = c.do("POST", "/api/typing/results", studentToken, request("sessionId", sessionID, "text", "abcde"))
	if code != http.StatusNotFound || errorCode(body) != "article_not_found" {
		t.Fatalf("result without an article = %d / %s", code, errorCode(body))
	}
	code, body = c.do("POST", "/api/typing/results", studentToken, request("sessionId", sessionID, "articleId", articleID, "text", "abcde"))
	if wpm := body.num("wpm"); code != http.StatusOK || wpm <= 0 {
		t.Fatalf("save free article result = %d: %v", code, body)
	}

	code, body = c.do("GET", fmt.Sprintf("/api/typing/sessions/%d/results", sessionID), teacher, nil)
	results := body.objects("results")
	if code != http.StatusOK || len(results) != 1 || results[0].boolean("submitted") != true {
		t.Fatalf("free article results = %d: %v", code, body)
	}

	if code, body := c.do("POST", fmt.Sprintf("/api/typing/sessions/%d/stop", sessionID), teacher, nil); code != http.StatusOK {
		t.Fatalf("stop free article typing = %d: %v", code, body)
	}
}

func TestClassroomUpdateValidationIsAtomic(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()
	studentToken, _ := c.registerOK(teacher, "Atomic Student", "demo1234", 2)

	code, body := c.do("PUT", "/api/classroom", teacher, request("className", "Class 02", "seatRows", 31))
	if code != http.StatusBadRequest || errorCode(body) != "invalid_seat_rows" {
		t.Fatalf("invalid update = %d / %s", code, errorCode(body))
	}
	if code, body := c.do("GET", "/api/classroom", studentToken, nil); code != http.StatusOK {
		t.Fatalf("rejected update cleared the student session: %d %v", code, body)
	}
	_, body = c.do("GET", "/api/classroom", teacher, nil)
	if name := body.obj("class").str("name"); name != "Class 01" {
		t.Fatalf("class switched despite rejected update: %v", name)
	}
}

func TestDeleteStudentWithQuickAnswer(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()
	studentToken, studentBody := c.registerOK(teacher, "Answer Student", "demo1234", 3)
	studentID := studentBody.obj("user").integer("id")

	code, body := c.do("POST", "/api/quick-response", teacher, request("question", "Pick", "options", []string{"A", "B"}, "correctIndex", 0, "durationSeconds", 60))
	if code != http.StatusOK {
		t.Fatalf("start quick response = %d: %v", code, body)
	}
	responseID := body.obj("response").integer("id")
	if code, body := c.do("POST", fmt.Sprintf("/api/quick-response/%d/answer", responseID), studentToken,
		request("optionIndex", 0)); code != http.StatusOK {
		t.Fatalf("answer = %d: %v", code, body)
	}

	if code, body := c.do("DELETE", fmt.Sprintf("/api/students/%d", studentID), teacher, nil); code != http.StatusOK {
		t.Fatalf("delete student with quick answer = %d: %v", code, body)
	}
}

func TestDeleteClassWithReferences(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()

	c.setHostname(teacher, 4, "PC-04")
	enroll := c.createCode(teacher)
	status, body := c.register(enroll, "Ref Student", "demo1234", "PC-04", "fp-04")
	if status != http.StatusOK {
		t.Fatalf("register = %d: %v", status, body)
	}
	studentToken := body.str("token")
	studentID := body.obj("user").integer("id")

	code, body := c.do("POST", "/api/quick-response", teacher, request("question", "Pick", "options", []string{"A", "B"}, "correctIndex", 1, "durationSeconds", 60))
	if code != http.StatusOK {
		t.Fatalf("start quick response = %d: %v", code, body)
	}
	responseID := body.obj("response").integer("id")
	if code, body := c.do("POST", fmt.Sprintf("/api/quick-response/%d/answer", responseID), studentToken,
		request("optionIndex", 1)); code != http.StatusOK {
		t.Fatalf("answer = %d: %v", code, body)
	}

	code, body = c.do("POST", "/api/classes", teacher, request("name", "Target"))
	if code != http.StatusOK {
		t.Fatalf("create target class = %d: %v", code, body)
	}
	targetID := body.integer("id")
	if code, _ := c.do("PUT", "/api/classroom", teacher, request("classId", targetID)); code != http.StatusOK {
		t.Fatalf("switch class = %d", code)
	}

	code, body = c.do("DELETE", "/api/classes/1", teacher, nil)
	if code != http.StatusConflict || errorCode(body) != "class_in_use" {
		t.Fatalf("delete referenced class = %d / %s", code, errorCode(body))
	}
	code, body = c.do("DELETE", fmt.Sprintf("/api/classes/1?moveTo=%d", targetID), teacher, nil)
	if code != http.StatusOK {
		t.Fatalf("delete class with move = %d: %v", code, body)
	}

	_, body = c.do("GET", "/api/students", teacher, nil)
	found := false
	for _, raw := range body.objects("students") {
		if raw.integer("id") == studentID {
			found = true
		}
	}
	if !found {
		t.Fatalf("moved student missing from the target class")
	}
	_, body = c.do("GET", "/api/quick-response", teacher, nil)
	if body.isNull("response") {
		t.Fatalf("quick response history was lost")
	}
}

func TestLargeAttachmentAccepted(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()
	_, studentBody := c.registerOK(teacher, "File Student", "demo1234", 5)
	studentID := studentBody.obj("user").integer("id")

	data := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte("x"), 2<<20))
	code, body := c.do("POST", "/api/messages", teacher, request("studentId", studentID, "attachmentName", "big.bin", "attachmentData", data))
	if code != http.StatusOK {
		t.Fatalf("2 MB attachment = %d: %v", code, body)
	}
}

func TestTypingSessionsAreClassScoped(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()
	code, body := c.do("POST", "/api/typing/articles", teacher, request("title", "Scoped Article", "body", "hello", "language", "en"))
	if code != http.StatusOK {
		t.Fatalf("create article = %d: %v", code, body)
	}
	articleID := body.integer("id")
	if code, body := c.do("POST", "/api/typing/sessions", teacher, request("articleId", articleID, "mode", "fixed", "durationMinutes", 5)); code != http.StatusOK {
		t.Fatalf("start typing = %d: %v", code, body)
	}

	code, body = c.do("POST", "/api/classes", teacher, request("name", "Typing Target"))
	if code != http.StatusOK {
		t.Fatalf("create class = %d: %v", code, body)
	}
	targetID := body.integer("id")
	if code, _ := c.do("PUT", "/api/classroom", teacher, request("classId", targetID)); code != http.StatusOK {
		t.Fatalf("switch class = %d", code)
	}
	_, body = c.do("GET", "/api/typing/sessions", teacher, nil)
	if body.arrayLen("sessions") != 0 {
		t.Fatalf("sessions from another class leaked: %v", body.value("sessions"))
	}
}

func TestOnlyDraftsCanBePublished(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()

	code, body := c.do("POST", "/api/guides", teacher, request("title", "Publish Once", "blocks", json.RawMessage(`[{"kind":"text","body":"x"}]`)))
	if code != http.StatusOK {
		t.Fatalf("create guide = %d: %v", code, body)
	}
	guideID := body.integer("id")
	if code, body := c.do("POST", fmt.Sprintf("/api/guides/%d/publish", guideID), teacher, request()); code != http.StatusOK {
		t.Fatalf("publish guide = %d: %v", code, body)
	}
	code, body = c.do("POST", fmt.Sprintf("/api/guides/%d/publish", guideID), teacher, request())
	if code != http.StatusConflict || errorCode(body) != "guide_locked" {
		t.Fatalf("republish guide = %d / %s", code, errorCode(body))
	}

	code, body = c.do("POST", "/api/quizzes", teacher, request("title", "Publish Once", "modules", json.RawMessage(`[{"kind":"judge","correct":true}]`)))
	if code != http.StatusOK {
		t.Fatalf("create quiz = %d: %v", code, body)
	}
	quizID := body.integer("id")
	if code, body := c.do("POST", fmt.Sprintf("/api/quizzes/%d/publish", quizID), teacher, request()); code != http.StatusOK {
		t.Fatalf("publish quiz = %d: %v", code, body)
	}
	code, body = c.do("POST", fmt.Sprintf("/api/quizzes/%d/publish", quizID), teacher, request())
	if code != http.StatusConflict || errorCode(body) != "quiz_locked" {
		t.Fatalf("republish quiz = %d / %s", code, errorCode(body))
	}
}

func TestCORSAllowlist(t *testing.T) {
	c := newClient(t)
	originHeader := func(origin string) string {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, c.base+"/api/health", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", origin)
		resp, err := c.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		return resp.Header.Get("Access-Control-Allow-Origin")
	}
	if got := originHeader("http://evil.example"); got != "" {
		t.Fatalf("public origin allowed: %q", got)
	}
	for _, origin := range []string{"http://localhost:5173", "tauri://localhost", "http://192.168.1.20:1420"} {
		if got := originHeader(origin); got != origin {
			t.Fatalf("origin %s = %q", origin, got)
		}
	}
}

func TestEventsDefaultToLive(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/api/events?token="+teacher, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		t.Fatalf("sse: %v", err)
	}
	defer resp.Body.Close()

	if code, body := c.do("PUT", "/api/classroom", teacher, request("lessonTopic", "Live")); code != http.StatusOK {
		t.Fatalf("update classroom = %d: %v", code, body)
	}
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "event: ") {
			if line != "event: classroom.updated" {
				t.Fatalf("stale event replayed: %q", line)
			}
			return
		}
	}
	t.Fatalf("live event not received: %v", scanner.Err())
}

func TestQuickResponseFlow(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()
	studentToken, _ := c.registerOK(teacher, "Quick Student", "demo1234", 4)

	code, body := c.do("POST", "/api/quick-response", teacher, request("question", "Pick B", "options", []string{"A", "B", "C"}, "correctIndex", 1, "durationSeconds", 60))
	if code != http.StatusOK {
		t.Fatalf("start quick response = %d: %v", code, body)
	}
	response := body.obj("response")
	id := response.integer("id")

	code, body = c.do("GET", "/api/quick-response", studentToken, nil)
	studentView := body.obj("response")
	if code != http.StatusOK || studentView.str("question") != "Pick B" {
		t.Fatalf("student quick response = %d: %v", code, body)
	}
	if studentView.has("correctIndex") {
		t.Fatalf("correct index leaked before the end: %v", studentView)
	}

	code, body = c.do("POST", fmt.Sprintf("/api/quick-response/%d/answer", id), studentToken, request("optionIndex", 1))
	if code != http.StatusOK || body.num("selected") != float64(1) {
		t.Fatalf("answer = %d: %v", code, body)
	}
	code, body = c.do("POST", fmt.Sprintf("/api/quick-response/%d/answer", id), studentToken, request("optionIndex", 2))
	if code != http.StatusConflict || errorCode(body) != "already_answered" {
		t.Fatalf("second answer = %d / %s", code, errorCode(body))
	}

	code, body = c.do("GET", "/api/quick-response", teacher, nil)
	teacherView := body.obj("response")
	counts := teacherView.numbers("counts")
	if code != http.StatusOK || int(counts[1]) != 1 || teacherView.arrayLen("answers") != 1 {
		t.Fatalf("teacher quick response = %d: %v", code, body)
	}

	code, body = c.do("POST", fmt.Sprintf("/api/quick-response/%d/end", id), teacher, nil)
	if code != http.StatusOK || body.obj("response").str("status") != "ended" {
		t.Fatalf("end quick response = %d: %v", code, body)
	}

	code, body = c.do("GET", "/api/quick-response", studentToken, nil)
	studentView = body.obj("response")
	if code != http.StatusOK || studentView.str("result") != "correct" || studentView.num("correctIndex") != float64(1) {
		t.Fatalf("student result = %d: %v", code, body)
	}

	code, body = c.do("POST", fmt.Sprintf("/api/quick-response/%d/answer", id), studentToken, request("optionIndex", 0))
	if code != http.StatusConflict || errorCode(body) != "response_closed" {
		t.Fatalf("answer after end = %d / %s", code, errorCode(body))
	}
}

func TestQuickResponseHistory(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()
	studentToken, _ := c.registerOK(teacher, "History Student", "demo1234", 4)

	code, body := c.do("GET", "/api/quick-response/history", teacher, nil)
	if code != http.StatusOK || body.arrayLen("items") != 0 {
		t.Fatalf("empty history = %d: %v", code, body)
	}
	if code, _ := c.do("GET", "/api/quick-response/history", studentToken, nil); code != http.StatusForbidden {
		t.Fatalf("student history = %d", code)
	}

	code, body = c.do("POST", "/api/quick-response", teacher, request("question", "First", "options", []string{"A", "B"}, "correctIndex", 0, "durationSeconds", 60))
	if code != http.StatusOK {
		t.Fatalf("start first = %d: %v", code, body)
	}
	firstID := body.obj("response").integer("id")
	if code, body := c.do("POST", fmt.Sprintf("/api/quick-response/%d/answer", firstID), studentToken, request("optionIndex", 0)); code != http.StatusOK {
		t.Fatalf("answer first = %d: %v", code, body)
	}
	if code, body := c.do("POST", fmt.Sprintf("/api/quick-response/%d/end", firstID), teacher, nil); code != http.StatusOK {
		t.Fatalf("end first = %d: %v", code, body)
	}

	code, body = c.do("POST", "/api/quick-response", teacher, request("question", "Second", "options", []string{"A", "B"}, "correctIndex", 1, "durationSeconds", 60))
	if code != http.StatusOK {
		t.Fatalf("start second = %d: %v", code, body)
	}
	secondID := body.obj("response").integer("id")

	code, body = c.do("GET", "/api/quick-response/history", teacher, nil)
	if code != http.StatusOK {
		t.Fatalf("history = %d: %v", code, body)
	}
	items := body.objects("items")
	if len(items) != 1 || items[0].str("question") != "First" || items[0].str("status") != "ended" {
		t.Fatalf("history after first end = %v", items)
	}
	if items[0].str("endedAt") == "" || items[0].integer("correctIndex") != 0 || items[0].arrayLen("answers") != 1 {
		t.Fatalf("history detail = %v", items[0])
	}
	if counts := items[0].numbers("counts"); len(counts) < 1 || int(counts[0]) != 1 {
		t.Fatalf("history counts = %v", counts)
	}

	if code, body := c.do("POST", fmt.Sprintf("/api/quick-response/%d/end", secondID), teacher, nil); code != http.StatusOK {
		t.Fatalf("end second = %d: %v", code, body)
	}
	code, body = c.do("GET", "/api/quick-response/history", teacher, nil)
	items = body.objects("items")
	if code != http.StatusOK || len(items) != 2 || items[0].str("question") != "Second" || items[1].str("question") != "First" {
		t.Fatalf("ordered history = %d: %v", code, body)
	}
}

func TestEnrollmentRequests(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()

	status, body := c.do("POST", "/api/enrollment/request", "", request("hostname", "NEW-PC", "fingerprint", "fp-new"))
	if status != http.StatusOK {
		t.Fatalf("enrollment request = %d: %v", status, body)
	}
	requestID := body.integer("id")

	status, body = c.do("POST", "/api/enrollment/request", "", request("hostname", "NEW-PC", "fingerprint", "fp-new"))
	if status != http.StatusOK || body.integer("id") != requestID {
		t.Fatalf("duplicate request = %d: %v", status, body)
	}

	_, body = c.do("GET", "/api/classroom", teacher, nil)
	if body.arrayLen("enrollmentRequests") != 1 {
		t.Fatalf("pending requests = %v", body.value("enrollmentRequests"))
	}

	c.setHostname(teacher, 3, "OLD-PC")
	status, body = c.do("POST", fmt.Sprintf("/api/enrollment/requests/%d/approve", requestID), teacher, request("seat", 3))
	if status != http.StatusOK {
		t.Fatalf("approve request = %d: %v", status, body)
	}

	status, body = c.do("GET", "/api/machines", teacher, nil)
	seat3 := body.objects("machines")[2]
	if seat3.str("hostname") != "NEW-PC" || seat3.str("fingerprint") != "fp-new" {
		t.Fatalf("approved mapping = %v", seat3)
	}

	_, body = c.do("GET", "/api/classroom", teacher, nil)
	if body.has("enrollmentRequests") && body.arrayLen("enrollmentRequests") != 0 {
		t.Fatalf("requests should be empty after approval: %v", body.value("enrollmentRequests"))
	}

	enroll := c.createCode(teacher)
	status, body = c.register(enroll, "New Student", "secret123", "NEW-PC", "fp-new")
	if status != http.StatusOK {
		t.Fatalf("register approved machine = %d: %v", status, body)
	}

	status, body = c.do("POST", "/api/enrollment/request", "", request("hostname", "OTHER-PC", "fingerprint", "fp-other"))
	otherID := body.integer("id")
	status, body = c.do("POST", fmt.Sprintf("/api/enrollment/requests/%d/reject", otherID), teacher, nil)
	if status != http.StatusOK {
		t.Fatalf("reject request = %d: %v", status, body)
	}
	status, body = c.do("POST", fmt.Sprintf("/api/enrollment/requests/%d/approve", otherID), teacher, request("seat", 4))
	if status != http.StatusConflict || errorCode(body) != "request_resolved" {
		t.Fatalf("approve rejected request = %d / %s", status, errorCode(body))
	}

	status, _ = c.do("POST", fmt.Sprintf("/api/enrollment/requests/%d/approve", requestID), "", request("seat", 2))
	if status != http.StatusUnauthorized {
		t.Fatalf("anonymous approve = %d", status)
	}
}

func TestMessagingFlow(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()

	studentToken, studentBody := c.registerOK(teacher, "Msg Student", "demo1234", 7)
	studentID := studentBody.obj("user").integer("id")
	otherToken, _ := c.registerOK(teacher, "Other Student", "demo1234", 8)

	code, body := c.do("POST", "/api/messages", studentToken, request("body", "Hello teacher"))
	if code != http.StatusOK {
		t.Fatalf("student message = %d: %v", code, body)
	}

	code, body = c.do("GET", "/api/messages", teacher, nil)
	if code != http.StatusOK || body.arrayLen("threads") != 2 {
		t.Fatalf("threads = %d: %v", code, body)
	}
	unread := 0
	for _, raw := range body.objects("threads") {
		thread := raw
		if thread.integer("studentId") == studentID {
			unread = int(thread.num("unread"))
		}
	}
	if unread != 1 {
		t.Fatalf("unread = %d", unread)
	}

	code, body = c.do("GET", fmt.Sprintf("/api/messages?studentId=%d", studentID), teacher, nil)
	if code != http.StatusOK || body.arrayLen("messages") != 1 {
		t.Fatalf("thread messages = %d: %v", code, body)
	}

	code, body = c.do("POST", "/api/messages", teacher, request("studentId", studentID, "body", "Hello student"))
	if code != http.StatusOK {
		t.Fatalf("teacher message = %d: %v", code, body)
	}

	code, body = c.do("GET", "/api/messages", studentToken, nil)
	if code != http.StatusOK || body.arrayLen("messages") != 2 {
		t.Fatalf("student thread = %d: %v", code, body)
	}

	code, body = c.do("POST", "/api/messages", teacher, request("studentId", studentID, "attachmentName", "note.txt", "attachmentData", "aGVsbG8="))
	if code != http.StatusOK {
		t.Fatalf("attachment message = %d: %v", code, body)
	}
	messageID := body.integer("id")

	fetch := func(token string) (*http.Response, string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/api/messages/%d/attachment", c.base, messageID), nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := c.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp, string(raw)
	}
	resp, content := fetch(studentToken)
	if resp.StatusCode != http.StatusOK || content != "hello" {
		t.Fatalf("attachment = %d %q", resp.StatusCode, content)
	}
	resp, _ = fetch(otherToken)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("other student attachment = %d", resp.StatusCode)
	}

	code, body = c.do("PUT", fmt.Sprintf("/api/students/%d/mute", studentID), teacher, request("minutes", 5, "reason", "noise"))
	if code != http.StatusOK {
		t.Fatalf("mute = %d: %v", code, body)
	}
	code, body = c.do("POST", "/api/messages", studentToken, request("body", "muted?"))
	if code != http.StatusForbidden || errorCode(body) != "muted" {
		t.Fatalf("muted message = %d / %s", code, errorCode(body))
	}
	code, body = c.do("DELETE", fmt.Sprintf("/api/students/%d/mute", studentID), teacher, nil)
	if code != http.StatusOK {
		t.Fatalf("unmute = %d: %v", code, body)
	}
	code, body = c.do("POST", "/api/messages", studentToken, request("body", "after mute"))
	if code != http.StatusOK {
		t.Fatalf("message after mute = %d: %v", code, body)
	}

	code, body = c.do("POST", "/api/messages", studentToken, request("body", "  "))
	if code != http.StatusBadRequest || errorCode(body) != "empty_message" {
		t.Fatalf("empty message = %d / %s", code, errorCode(body))
	}
}

func TestAdminManagement(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()

	studentToken, studentBody := c.registerOK(teacher, "Manage Student", "demo1234", 9)
	studentID := studentBody.obj("user").integer("id")

	status, body := c.do("POST", "/api/classes", teacher, request("name", "Class 09"))
	if status != http.StatusOK {
		t.Fatalf("create class = %d: %v", status, body)
	}
	classID := body.integer("id")

	status, body = c.do("PUT", fmt.Sprintf("/api/students/%d/placement", studentID), teacher,
		request("classId", classID, "seat", 5))
	if status != http.StatusOK {
		t.Fatalf("move student = %d: %v", status, body)
	}
	if status, _ := c.do("GET", "/api/me", studentToken, nil); status != http.StatusUnauthorized {
		t.Fatalf("moved student session = %d", status)
	}

	status, body = c.do("GET", "/api/export", teacher, nil)
	if status != http.StatusOK || body.arrayLen("classes") != 3 {
		t.Fatalf("export = %d: %v", status, body.value("classes"))
	}

	status, body = c.do("DELETE", fmt.Sprintf("/api/students/%d", studentID), teacher, nil)
	if status != http.StatusOK {
		t.Fatalf("delete student = %d: %v", status, body)
	}

	status, body = c.do("DELETE", "/api/classes/1", teacher, nil)
	if status != http.StatusConflict || errorCode(body) != "current_class" {
		t.Fatalf("delete current class = %d / %s", status, errorCode(body))
	}

	status, body = c.do("DELETE", fmt.Sprintf("/api/classes/%d", classID), teacher, nil)
	if status != http.StatusOK {
		t.Fatalf("delete class = %d: %v", status, body)
	}

	blocked := false
	for i := 0; i < 12; i++ {
		status, _ = c.do("POST", "/api/auth/login", "", request("role", "teacher", "username", "teacher", "password", "wrong"))
		if status == http.StatusTooManyRequests {
			blocked = true
			break
		}
	}
	if !blocked {
		t.Fatalf("login attempts were not rate limited")
	}
}

func TestEventReplay(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	url := c.base + "/api/events?since=0&token=" + teacher
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		t.Fatalf("sse: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("sse status = %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("content type = %s", ct)
	}

	scanner := bufio.NewScanner(resp.Body)
	var seen []string
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if len(seen) > 0 {
				break
			}
			continue
		}
		if strings.HasPrefix(line, "event: ") {
			seen = append(seen, strings.TrimPrefix(line, "event: "))
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scan sse: %v", err)
	}
	if len(seen) == 0 || seen[0] != "teacher.online" {
		t.Fatalf("replayed events = %v", seen)
	}

	// Live events for an already connected client arrive without replay.
	if code, body := c.do("PUT", "/api/classroom", teacher, request("lessonTopic", "Live")); code != http.StatusOK {
		t.Fatalf("update classroom = %d: %v", code, body)
	}
	live := false
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if live {
				break
			}
			continue
		}
		if line == "event: classroom.updated" {
			live = true
		}
	}
	if !live {
		t.Fatalf("did not receive live classroom.updated event")
	}
}

func TestSeatLimitFollowsSeatCount(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()
	if code, body := c.do("PUT", "/api/classroom", teacher, request("seatRows", 1, "seatColumns", 2)); code != http.StatusOK {
		t.Fatalf("set seat count = %d: %v", code, body)
	}

	status, body := c.do("PUT", "/api/machines/3", teacher, request("hostname", "PC-03"))
	if status != http.StatusBadRequest || errorCode(body) != "invalid_seat" {
		t.Fatalf("hostname beyond seat count = %d / %s", status, errorCode(body))
	}

	status, body = c.do("PUT", "/api/machines/roster", teacher, request("hostnames", []string{"A", "B", "C"}))
	if status != http.StatusBadRequest || errorCode(body) != "invalid_roster" {
		t.Fatalf("roster beyond seat count = %d / %s", status, errorCode(body))
	}
}

func TestSeatCountCannotHideSeatedStudents(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()
	c.registerOK(teacher, "Seated Student", "demo1234", 5)

	status, body := c.do("PUT", "/api/classroom", teacher, request("seatRows", 2, "seatColumns", 2))
	if status != http.StatusConflict || errorCode(body) != "seat_in_use" {
		t.Fatalf("shrink below a seated student = %d / %s", status, errorCode(body))
	}
	if status, body := c.do("PUT", "/api/classroom", teacher, request("seatRows", 1, "seatColumns", 5)); status != http.StatusOK {
		t.Fatalf("shrink to the occupied seat = %d: %v", status, body)
	}
}

func TestEventsAreRoleScoped(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()
	studentToken, _ := c.registerOK(teacher, "Scope Student", "demo1234", 7)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/api/events?token="+studentToken, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		t.Fatalf("sse: %v", err)
	}
	defer resp.Body.Close()

	c.registerOK(teacher, "Other Student", "demo1234", 8)
	if code, body := c.do("PUT", "/api/classroom", teacher, request("lessonTopic", "Scoped")); code != http.StatusOK {
		t.Fatalf("update classroom = %d: %v", code, body)
	}

	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "event: ") {
			if line != "event: classroom.updated" {
				t.Fatalf("student received a teacher-only event: %q", line)
			}
			return
		}
	}
	t.Fatalf("student-visible event not received: %v", scanner.Err())
}

func TestClassSwitchClosesLiveActivities(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()

	code, body := c.do("POST", "/api/typing/articles", teacher, request("title", "Live", "body", "abc", "language", "en"))
	if code != http.StatusOK {
		t.Fatalf("create article = %d: %v", code, body)
	}
	articleID := body.integer("id")
	code, body = c.do("POST", "/api/typing/sessions", teacher, request("articleId", articleID, "mode", "fixed", "durationMinutes", 10))
	if code != http.StatusOK {
		t.Fatalf("start typing = %d: %v", code, body)
	}
	firstID := body.integer("id")
	code, body = c.do("POST", "/api/typing/sessions", teacher, request("articleId", articleID, "mode", "fixed", "durationMinutes", 10))
	if code != http.StatusOK {
		t.Fatalf("restart typing = %d: %v", code, body)
	}
	secondID := body.integer("id")

	sessionEnded := func(id int64) bool {
		code, body := c.do("GET", "/api/typing/sessions", teacher, nil)
		if code != http.StatusOK {
			t.Fatalf("list sessions = %d: %v", code, body)
		}
		for _, raw := range body.objects("sessions") {
			item := raw
			if item.integer("id") == id {
				return item.has("endedAt")
			}
		}
		return false
	}
	if !sessionEnded(firstID) {
		t.Fatalf("previous typing session was not closed when a new one started")
	}

	code, body = c.do("POST", "/api/quick-response", teacher, request("question", "Q", "options", []string{"A", "B"}, "correctIndex", 0, "durationSeconds", 60))
	if code != http.StatusOK {
		t.Fatalf("start quick response = %d: %v", code, body)
	}
	if code, body := c.do("PUT", "/api/classroom", teacher, request("className", "Class 02")); code != http.StatusOK {
		t.Fatalf("switch class = %d: %v", code, body)
	}
	if code, body := c.do("PUT", "/api/classroom", teacher, request("className", "Class 01")); code != http.StatusOK {
		t.Fatalf("switch back = %d: %v", code, body)
	}

	if !sessionEnded(secondID) {
		t.Fatalf("typing session stayed live after the class switched")
	}
	code, body = c.do("GET", "/api/quick-response", teacher, nil)
	response := body.objOrNil("response")
	if code != http.StatusOK || response == nil || response.str("status") != "ended" {
		t.Fatalf("quick response stayed live after the class switched = %d: %v", code, body)
	}
}

func TestReleaseStudentSession(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()
	studentToken, body := c.registerOK(teacher, "Stuck Student", "demo1234", 9)
	studentID := body.obj("user").integer("id")

	code, snap := c.do("GET", "/api/classroom", teacher, nil)
	if code != http.StatusOK || snap.arrayLen("presence") != 1 {
		t.Fatalf("presence before release = %d: %v", code, snap.value("presence"))
	}
	code, snap = c.do("DELETE", fmt.Sprintf("/api/students/%d/session", studentID), teacher, nil)
	if code != http.StatusOK || (snap.has("presence") && snap.arrayLen("presence") != 0) {
		t.Fatalf("release = %d: %v", code, snap.value("presence"))
	}
	if code, _ := c.do("GET", "/api/me", studentToken, nil); code != http.StatusUnauthorized {
		t.Fatalf("released student session = %d", code)
	}
}

func TestRegisterAttemptsAreRateLimited(t *testing.T) {
	c := newClient(t)
	for i := 0; i < 12; i++ {
		status, _ := c.register("NOPE1234", "Rate Student", "secret123", "PC-01", "fp-rate")
		if status == http.StatusTooManyRequests {
			return
		}
	}
	t.Fatalf("registration attempts were not rate limited")
}

func TestTeacherPasswordChange(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()

	code, body := c.do("PUT", "/api/auth/password", teacher, request("currentPassword", "wrong", "newPassword", "new-secret"))
	if code != http.StatusUnauthorized || errorCode(body) != "invalid_current_password" {
		t.Fatalf("wrong current password = %d / %s", code, errorCode(body))
	}
	code, body = c.do("PUT", "/api/auth/password", teacher, request("currentPassword", "los666", "newPassword", "short"))
	if code != http.StatusBadRequest || errorCode(body) != "weak_new_password" {
		t.Fatalf("weak new password = %d / %s", code, errorCode(body))
	}
	code, body = c.do("PUT", "/api/auth/password", teacher, request("currentPassword", "los666", "newPassword", "new-secret"))
	if code != http.StatusOK {
		t.Fatalf("change password = %d: %v", code, body)
	}
	if code, _ := c.do("GET", "/api/me", teacher, nil); code != http.StatusOK {
		t.Fatalf("current session did not survive the change")
	}
	if code, _ := c.do("POST", "/api/auth/login", "", request("role", "teacher", "username", "teacher", "password", "los666")); code != http.StatusUnauthorized {
		t.Fatalf("old password still works = %d", code)
	}
	if code, _ := c.do("POST", "/api/auth/login", "", request("role", "teacher", "username", "teacher", "password", "new-secret")); code != http.StatusOK {
		t.Fatalf("new password does not work = %d", code)
	}
}

func TestStudentPasswordChange(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()
	studentToken, _ := c.registerOK(teacher, "Password Student", "demo1234", 4)

	code, body := c.do("PUT", "/api/auth/password", studentToken, request("currentPassword", "wrong", "newPassword", "new-secret"))
	if code != http.StatusUnauthorized || errorCode(body) != "invalid_current_password" {
		t.Fatalf("wrong current password = %d / %s", code, errorCode(body))
	}
	code, body = c.do("PUT", "/api/auth/password", studentToken, request("currentPassword", "demo1234", "newSecret", "new-secret"))
	if code != http.StatusBadRequest {
		t.Fatalf("unknown field = %d: %v", code, body)
	}
	code, body = c.do("PUT", "/api/auth/password", studentToken, request("currentPassword", "demo1234", "newPassword", "new-secret"))
	if code != http.StatusOK {
		t.Fatalf("change student password = %d: %v", code, body)
	}
	if code, _ := c.do("GET", "/api/me", studentToken, nil); code != http.StatusOK {
		t.Fatalf("student session did not survive the change")
	}
	if code, _ := c.studentLogin("Class 01", "Password Student", "demo1234", "PC-04", "fp-04"); code != http.StatusUnauthorized {
		t.Fatalf("old student password still works = %d", code)
	}
	if code, body := c.studentLogin("Class 01", "Password Student", "new-secret", "PC-04", "fp-04"); code != http.StatusOK {
		t.Fatalf("new student password does not work = %d: %v", code, body)
	}
}

func TestBulkHostnameSwap(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()
	c.setHostname(teacher, 1, "PC-A")
	c.setHostname(teacher, 2, "PC-B")

	status, body := c.do("PUT", "/api/machines/roster", teacher, request("hostnames", []string{"PC-B", "PC-A"}))
	if status != http.StatusOK {
		t.Fatalf("swap roster = %d: %v", status, body)
	}
	_, body = c.do("GET", "/api/machines", teacher, nil)
	machines := body.objects("machines")
	if machines[0].str("hostname") != "PC-B" || machines[1].str("hostname") != "PC-A" {
		t.Fatalf("swapped machines = %v", machines[:2])
	}

	c.setHostname(teacher, 3, "PC-C")
	status, body = c.do("PUT", "/api/machines/roster", teacher, request("hostnames", []string{"PC-C", "PC-D"}))
	if status != http.StatusConflict || errorCode(body) != "hostname_taken" {
		t.Fatalf("roster conflict = %d / %s", status, errorCode(body))
	}
	_, body = c.do("GET", "/api/machines", teacher, nil)
	if body.objects("machines")[0].str("hostname") != "PC-B" {
		t.Fatalf("failed roster was not rolled back: %v", body.value("machines"))
	}
}

func TestStudentDirectoryAndHistory(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()
	studentToken, registered := c.registerOK(teacher, "Student 01", "demo1234", 1)
	user := registered.obj("user")
	studentID := user.integer("id")

	code, body := c.do("GET", "/api/students", teacher, nil)
	if code != http.StatusOK || body.arrayLen("students") != 1 {
		t.Fatalf("current class students = %d: %v", code, body)
	}
	first := body.objects("students")[0]
	if first.isNull("points") || first.isNull("status") || first.isNull("lastSeenAt") {
		t.Fatalf("student roster fields = %v", first)
	}

	code, body = c.do("POST", "/api/classes", teacher, request("name", "Class 09"))
	if code != http.StatusOK {
		t.Fatalf("create class = %d: %v", code, body)
	}
	otherClass := body.integer("id")

	code, body = c.do("GET", fmt.Sprintf("/api/students?classId=%d", otherClass), teacher, nil)
	if code != http.StatusOK || body.arrayLen("students") != 0 {
		t.Fatalf("other class students = %d: %v", code, body)
	}

	code, body = c.do("GET", "/api/students?classId=999", teacher, nil)
	if code != http.StatusNotFound || errorCode(body) != "class_not_found" {
		t.Fatalf("missing class = %d / %s", code, errorCode(body))
	}

	code, body = c.do("GET", "/api/students?classId=abc", teacher, nil)
	if code != http.StatusBadRequest || errorCode(body) != "invalid_class" {
		t.Fatalf("invalid class = %d / %s", code, errorCode(body))
	}

	code, body = c.do("GET", fmt.Sprintf("/api/students/%d/history", studentID), teacher, nil)
	if code != http.StatusOK {
		t.Fatalf("student history = %d: %v", code, body)
	}
	student := body.obj("student")
	if student.str("name") != "Student 01" || student.str("className") != "Class 01" {
		t.Fatalf("history student = %v", student)
	}
	if body.isNull("session") {
		t.Fatalf("history session = %v", body.value("session"))
	}
	if !body.isNull("mute") {
		t.Fatalf("history mute = %v", body.value("mute"))
	}
	for _, key := range []string{"guides", "quizzes", "typing"} {
		if body.arrayLen(key) != 0 {
			t.Fatalf("history %s = %v", key, body.value(key))
		}
	}

	code, body = c.do("GET", fmt.Sprintf("/api/students/%d/history", studentID), studentToken, nil)
	if code != http.StatusForbidden {
		t.Fatalf("student history as student = %d: %v", code, body)
	}

	code, body = c.do("GET", "/api/students/999/history", teacher, nil)
	if code != http.StatusNotFound || errorCode(body) != "student_not_found" {
		t.Fatalf("missing student history = %d / %s", code, errorCode(body))
	}
}

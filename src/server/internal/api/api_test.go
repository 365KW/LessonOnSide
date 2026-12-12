package api_test

import (
	"bufio"
	"bytes"
	"context"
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
	database, err := db.Open(filepath.Join(t.TempDir(), "losd.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { database.Close() })

	srv := httptest.NewServer(api.New(database, "test"))
	t.Cleanup(srv.Close)
	return &client{t: t, base: srv.URL, http: srv.Client()}
}

func (c *client) do(method, path, token string, body any) (int, map[string]any) {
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
	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil && err != io.EOF {
		c.t.Fatalf("decode %s %s: %v", method, path, err)
	}
	return resp.StatusCode, payload
}

func (c *client) loginTeacher() string {
	c.t.Helper()
	code, body := c.do("POST", "/api/auth/login", "", map[string]any{
		"role": "teacher", "username": "teacher", "password": "demo",
	})
	if code != http.StatusOK {
		c.t.Fatalf("teacher login = %d: %v", code, body)
	}
	token, _ := body["token"].(string)
	if token == "" {
		c.t.Fatalf("teacher login returned no token: %v", body)
	}
	return token
}

func (c *client) studentLogin(class, name, password, hostname, fingerprint string, previous ...string) (int, map[string]any) {
	c.t.Helper()
	return c.do("POST", "/api/auth/login", "", map[string]any{
		"role": "student", "class": class, "name": name, "password": password,
		"hostname": hostname, "fingerprint": fingerprint, "previous": previous,
	})
}

func (c *client) setHostname(teacher string, seat int, hostname string) {
	c.t.Helper()
	status, body := c.do("PUT", fmt.Sprintf("/api/machines/%d", seat), teacher, map[string]any{"hostname": hostname})
	if status != http.StatusOK {
		c.t.Fatalf("set hostname seat %d = %d: %v", seat, status, body)
	}
}

func (c *client) createCode(teacher string) string {
	c.t.Helper()
	code, body := c.do("POST", "/api/codes", teacher, map[string]any{
		"ttlMinutes": 15,
	})
	if code != http.StatusOK {
		c.t.Fatalf("create code = %d: %v", code, body)
	}
	value, _ := body["code"].(string)
	if value == "" {
		c.t.Fatalf("create code returned no code: %v", body)
	}
	return value
}

func (c *client) register(code, name, password, hostname, fingerprint string) (int, map[string]any) {
	c.t.Helper()
	return c.do("POST", "/api/auth/register", "", map[string]any{
		"code": code, "name": name, "password": password,
		"hostname": hostname, "fingerprint": fingerprint,
	})
}

func (c *client) registerOK(teacher, name, password string, seat int) (string, map[string]any) {
	c.t.Helper()
	hostname := fmt.Sprintf("PC-%02d", seat)
	fingerprint := fmt.Sprintf("fp-%02d", seat)
	c.setHostname(teacher, seat, hostname)
	enroll := c.createCode(teacher)
	status, body := c.register(enroll, name, password, hostname, fingerprint)
	if status != http.StatusOK {
		c.t.Fatalf("register %s = %d: %v", name, status, body)
	}
	token, _ := body["token"].(string)
	if token == "" {
		c.t.Fatalf("register %s returned no token: %v", name, body)
	}
	return token, body
}

func errorCode(body map[string]any) string {
	errObj, ok := body["error"].(map[string]any)
	if !ok {
		return ""
	}
	code, _ := errObj["code"].(string)
	return code
}

func listLen(value any) int {
	items, ok := value.([]any)
	if !ok {
		return 0
	}
	return len(items)
}

func TestHealth(t *testing.T) {
	c := newClient(t)
	code, body := c.do("GET", "/api/health", "", nil)
	if code != http.StatusOK {
		t.Fatalf("health = %d: %v", code, body)
	}
	if body["status"] != "ok" {
		t.Fatalf("status = %v", body["status"])
	}

	code, body = c.do("GET", "/api/status", "", nil)
	if code != http.StatusOK {
		t.Fatalf("status = %d: %v", code, body)
	}
	if body["class"].(map[string]any)["name"] != "Class 01" || body["lessonActive"] != false {
		t.Fatalf("public status = %v", body)
	}
}

func TestRegistrationCodes(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()

	c.setHostname(teacher, 10, "PC-10")
	enroll := c.createCode(teacher)
	status, body := c.register(enroll, "New Student", "secret", "PC-10", "fp-10")
	if status != http.StatusOK {
		t.Fatalf("register = %d: %v", status, body)
	}
	user := body["user"].(map[string]any)
	if user["name"] != "New Student" || user["seat"] != float64(10) || user["machine"] != "Machine 10" {
		t.Fatalf("registered user = %v", user)
	}

	status, body = c.do("GET", "/api/students", teacher, nil)
	if status != http.StatusOK {
		t.Fatalf("list students = %d: %v", status, body)
	}
	roster := body["students"].([]any)
	if len(roster) != 1 {
		t.Fatalf("student roster = %v", roster)
	}
	firstStudent := roster[0].(map[string]any)
	studentID := int64(firstStudent["id"].(float64))
	status, body = c.do("PUT", fmt.Sprintf("/api/students/%d", studentID), teacher, map[string]any{"name": "Reviewed Student"})
	if status != http.StatusOK {
		t.Fatalf("rename student = %d: %v", status, body)
	}
	status, body = c.do("GET", "/api/students", teacher, nil)
	if roster := body["students"].([]any); roster[0].(map[string]any)["name"] != "Reviewed Student" {
		t.Fatalf("renamed roster = %v", roster)
	}

	status, body = c.register(enroll, "Other Student", "secret", "PC-10", "fp-10")
	if status != http.StatusConflict || errorCode(body) != "code_used_on_machine" {
		t.Fatalf("same code on same machine = %d / %s", status, errorCode(body))
	}
	secondCode := c.createCode(teacher)
	status, body = c.register(secondCode, "Other Student", "secret", "PC-10", "fp-10")
	if status != http.StatusConflict || errorCode(body) != "seat_registered" {
		t.Fatalf("duplicate machine = %d / %s", status, errorCode(body))
	}

	status, body = c.register(enroll, "Other Student", "secret", "PC-10", "fp-other")
	if status != http.StatusConflict || errorCode(body) != "fingerprint_mismatch" {
		t.Fatalf("changed fingerprint = %d / %s", status, errorCode(body))
	}

	c.setHostname(teacher, 11, "PC-11")
	status, body = c.register(enroll, "Clone Student", "secret", "PC-11", "fp-10")
	if status != http.StatusConflict || errorCode(body) != "fingerprint_conflict" {
		t.Fatalf("cloned fingerprint = %d / %s", status, errorCode(body))
	}

	status, body = c.register(enroll, "Reviewed Student", "secret", "PC-11", "fp-11")
	if status != http.StatusConflict || errorCode(body) != "name_taken" {
		t.Fatalf("duplicate name = %d / %s", status, errorCode(body))
	}

	c.setHostname(teacher, 12, "PC-12")
	status, body = c.do("PUT", "/api/machines/10", teacher, map[string]any{"hostname": "PC-12"})
	if status != http.StatusConflict || errorCode(body) != "hostname_taken" {
		t.Fatalf("duplicate hostname = %d / %s", status, errorCode(body))
	}

	status, body = c.register("NOPE1234", "Third Student", "secret", "PC-12", "fp-12")
	if status != http.StatusUnauthorized || errorCode(body) != "invalid_code" {
		t.Fatalf("invalid code = %d / %s", status, errorCode(body))
	}

	status, body = c.do("POST", "/api/codes", teacher, map[string]any{"ttlMinutes": 5})
	if status != http.StatusOK {
		t.Fatalf("create revocable code = %d: %v", status, body)
	}
	revokedID := int64(body["id"].(float64))
	revokedCode := body["code"].(string)
	status, body = c.do("POST", fmt.Sprintf("/api/codes/%d/revoke", revokedID), teacher, nil)
	if status != http.StatusOK {
		t.Fatalf("revoke code = %d: %v", status, body)
	}
	status, body = c.register(revokedCode, "Revoked Student", "secret", "PC-12", "fp-12")
	if status != http.StatusUnauthorized || errorCode(body) != "invalid_code" {
		t.Fatalf("revoked code = %d / %s", status, errorCode(body))
	}

	status, body = c.register(enroll, "Short", "abc", "PC-12", "fp-12")
	if status != http.StatusBadRequest || errorCode(body) != "weak_password" {
		t.Fatalf("weak password = %d / %s", status, errorCode(body))
	}

	status, body = c.register(enroll, "No Computer", "secret", "UNKNOWN-PC", "fp-unknown")
	if status != http.StatusConflict || errorCode(body) != "machine_not_enrolled" {
		t.Fatalf("unknown computer = %d / %s", status, errorCode(body))
	}

	// A known old fingerprint in the local history authorizes a hardware change.
	if code, body := c.do("POST", "/api/classroom/lesson/start", teacher, nil); code != http.StatusOK {
		t.Fatalf("start lesson = %d: %v", code, body)
	}
	status, body = c.studentLogin("", "Reviewed Student", "secret", "PC-10", "fp-auto", "fp-10")
	if status != http.StatusOK {
		t.Fatalf("known hardware change = %d / %s", status, errorCode(body))
	}
	status, body = c.studentLogin("", "Reviewed Student", "secret", "PC-10", "fp-auto")
	if status != http.StatusOK {
		t.Fatalf("auto-updated fingerprint should be accepted = %d / %s", status, errorCode(body))
	}
	status, body = c.studentLogin("", "Reviewed Student", "secret", "PC-10", "fp-10")
	if status != http.StatusConflict || errorCode(body) != "fingerprint_mismatch" {
		t.Fatalf("old fingerprint should be stale = %d / %s", status, errorCode(body))
	}

	// Teacher reset allows a replacement machine without local history.
	status, body = c.do("POST", "/api/machines/10/fingerprint/reset", teacher, nil)
	if status != http.StatusOK {
		t.Fatalf("reset fingerprint = %d: %v", status, body)
	}
	status, body = c.studentLogin("", "Reviewed Student", "secret", "PC-10", "fp-replaced")
	if status != http.StatusOK {
		t.Fatalf("replaced machine should enroll after reset: %d / %s", status, errorCode(body))
	}

	// A code belongs to the class that was current when it was created.
	if code, body := c.do("PUT", "/api/classroom", teacher, map[string]any{"className": "Class 02"}); code != http.StatusOK {
		t.Fatalf("switch class = %d: %v", code, body)
	}
	c.setHostname(teacher, 14, "PC-14")
	status, body = c.register(enroll, "Late Student", "secret", "PC-14", "fp-14")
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
	class := body["class"].(map[string]any)
	if class["name"] != "Class 01" {
		t.Fatalf("default class = %v", class["name"])
	}
	if body["lessonActive"] != false {
		t.Fatalf("lesson should start closed")
	}
	seats := body["seats"].([]any)
	if len(seats) != 60 {
		t.Fatalf("seats = %d", len(seats))
	}
	if hostname, ok := seats[0].(map[string]any)["hostname"]; ok && hostname != "" {
		t.Fatalf("machine roster should start empty")
	}

	// Self-registration creates the account; the same machine cannot be
	// registered twice. The lesson state does not gate sign-in.
	studentToken, _ := c.registerOK(teacher, "Student 01", "demo", 1)
	_, body = c.do("GET", "/api/classroom", teacher, nil)
	firstClass := body["classes"].([]any)[0].(map[string]any)
	if _, ok := firstClass["seatCount"]; ok {
		t.Fatalf("class must not include seatCount: %v", firstClass)
	}
	if rosterMap := firstClass["students"].(map[string]any); len(rosterMap) != 1 {
		t.Fatalf("class students = %v", rosterMap)
	}
	if code, _ := c.do("POST", "/api/auth/logout", studentToken, nil); code != http.StatusOK {
		t.Fatalf("logout after register = %d", code)
	}
	c.setHostname(teacher, 2, "PC-02")

	code, body = c.studentLogin("Class 01", "Student 01", "demo", "PC-01", "fp-01")
	if code != http.StatusOK {
		t.Fatalf("closed lesson login = %d: %v", code, body)
	}

	code, body = c.do("POST", "/api/classroom/lesson/start", teacher, nil)
	if code != http.StatusOK || body["lessonActive"] != true {
		t.Fatalf("start lesson = %d: %v", code, body)
	}
	if body["lessonStartedAt"] == "" || body["lessonStartedAt"] == nil {
		t.Fatalf("lessonStartedAt missing: %v", body)
	}

	// The client no longer sends a class; the server uses the current one.
	code, body = c.studentLogin("", "Student 01", "demo", "PC-01", "fp-01")
	if code != http.StatusOK {
		t.Fatalf("login without class = %d: %v", code, body)
	}

	code, body = c.studentLogin("Class 02", "Student 01", "demo", "PC-01", "fp-01")
	if code != http.StatusConflict || errorCode(body) != "wrong_class" {
		t.Fatalf("wrong class login = %d / %s", code, errorCode(body))
	}

	code, body = c.studentLogin("Class 01", "Student 01", "wrong", "PC-01", "fp-01")
	if code != http.StatusUnauthorized {
		t.Fatalf("wrong password = %d: %v", code, body)
	}

	code, body = c.studentLogin("Class 01", "Student 01", "demo", "PC-01", "fp-other")
	if code != http.StatusConflict || errorCode(body) != "fingerprint_mismatch" {
		t.Fatalf("fingerprint mismatch = %d / %s", code, errorCode(body))
	}

	code, body = c.studentLogin("Class 01", "Student 01", "demo", "PC-02", "fp-02")
	if code != http.StatusConflict || errorCode(body) != "wrong_machine" {
		t.Fatalf("wrong machine = %d / %s", code, errorCode(body))
	}

	code, body = c.do("POST", "/api/auth/login", "", map[string]any{
		"role": "student", "class": "Class 01", "name": "Student 01", "password": "demo", "seat": 5,
		"hostname": "PC-01", "fingerprint": "fp-01",
	})
	if code != http.StatusConflict || errorCode(body) != "seat_mismatch" {
		t.Fatalf("seat mismatch = %d / %s", code, errorCode(body))
	}

	code, body = c.studentLogin("Class 01", "Student 01", "demo", "PC-01", "fp-01")
	if code != http.StatusOK {
		t.Fatalf("student login = %d: %v", code, body)
	}
	studentToken, _ = body["token"].(string)
	user := body["user"].(map[string]any)
	if user["seat"] != float64(1) || user["machine"] != "Machine 01" {
		t.Fatalf("student echo = %v", user)
	}
	if user["className"] != "Class 01" || user["loginTime"] == "" {
		t.Fatalf("student echo missing class/time: %v", user)
	}

	code, body = c.do("GET", "/api/classroom", teacher, nil)
	presence := body["presence"].([]any)
	if code != http.StatusOK || len(presence) != 1 {
		t.Fatalf("presence = %d: %v", code, body)
	}
	first := presence[0].(map[string]any)
	for key, want := range map[string]any{
		"studentName": "Student 01",
		"seat":        float64(1),
		"machine":     "Machine 01",
		"occupiedBy":  "Student 01",
	} {
		if first[key] != want {
			t.Fatalf("presence.%s = %v, want %v", key, first[key], want)
		}
	}

	code, body = c.do("GET", "/api/classroom", studentToken, nil)
	if code != http.StatusOK {
		t.Fatalf("student classroom = %d: %v", code, body)
	}
	self := body["self"].(map[string]any)
	if self["machine"] != "Machine 01" || self["signedIn"] != true {
		t.Fatalf("student self = %v", self)
	}
	if _, hasPresence := body["presence"]; hasPresence {
		t.Fatalf("student must not receive the class presence list")
	}

	code, body = c.do("POST", "/api/classroom/lesson/end", studentToken, nil)
	if code != http.StatusForbidden {
		t.Fatalf("student end lesson = %d: %v", code, body)
	}

	code, _ = c.do("POST", "/api/auth/logout", studentToken, nil)
	if code != http.StatusOK {
		t.Fatalf("logout = %d", code)
	}
	_, body = c.do("GET", "/api/classroom", teacher, nil)
	if listLen(body["presence"]) != 0 {
		t.Fatalf("presence should be empty after logout")
	}

	code, body = c.do("POST", "/api/classroom/lesson/end", teacher, nil)
	if code != http.StatusOK || body["lessonActive"] != false {
		t.Fatalf("end lesson = %d: %v", code, body)
	}

	// Switching class closes the lesson and reloads the roster.
	code, body = c.do("PUT", "/api/classroom", teacher, map[string]any{
		"className": "Class 02", "lessonTopic": "Typing",
	})
	if code != http.StatusOK {
		t.Fatalf("switch class = %d: %v", code, body)
	}
	if body["class"].(map[string]any)["name"] != "Class 02" || body["lessonActive"] != false {
		t.Fatalf("class switch result = %v", body)
	}
	if body["lessonTopic"] != "Typing" {
		t.Fatalf("topic = %v", body["lessonTopic"])
	}

	// The old class token no longer works after a class switch.
	code, body = c.do("GET", "/api/classroom", studentToken, nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("old class token = %d: %v", code, body)
	}

	classTwoToken, _ := c.registerOK(teacher, "Student 01", "demo", 5)

	code, body = c.studentLogin("Class 02", "Student 01", "demo", "PC-05", "fp-05")
	if code != http.StatusOK {
		t.Fatalf("new class closed login = %d: %v", code, body)
	}

	code, _ = c.do("POST", "/api/classroom/lesson/start", teacher, nil)
	if code != http.StatusOK {
		t.Fatalf("start after switch = %d", code)
	}

	code, body = c.studentLogin("Class 02", "Student 01", "demo", "PC-05", "fp-05")
	if code != http.StatusOK {
		t.Fatalf("class 02 login = %d: %v", code, body)
	}
	rotatedToken, _ := body["token"].(string)

	// Signing in again rotates the token; the old one stops working.
	code, _ = c.studentLogin("Class 02", "Student 01", "demo", "PC-05", "fp-05")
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

	code, body := c.do("POST", "/api/classes", teacher, map[string]any{
		"name": "Class 03", "grade": "Grade 7", "room": "Lab 2",
	})
	if code != http.StatusOK {
		t.Fatalf("create class = %d: %v", code, body)
	}
	if body["name"] != "Class 03" || body["room"] != "Lab 2" {
		t.Fatalf("created class = %v", body)
	}

	code, body = c.do("POST", "/api/classes", teacher, map[string]any{"name": "class 03"})
	if code != http.StatusConflict || errorCode(body) != "class_exists" {
		t.Fatalf("duplicate class = %d / %s", code, errorCode(body))
	}

	code, body = c.do("POST", "/api/classes", teacher, map[string]any{"name": ""})
	if code != http.StatusBadRequest || errorCode(body) != "invalid_name" {
		t.Fatalf("empty class name = %d / %s", code, errorCode(body))
	}

	code, body = c.do("GET", "/api/classroom", teacher, nil)
	if code != http.StatusOK || listLen(body["classes"]) != 3 {
		t.Fatalf("classes = %d: %v", code, body["classes"])
	}
	if body["seatCount"] != float64(60) {
		t.Fatalf("default seat count = %v", body["seatCount"])
	}

	// The seat count belongs to the classroom, not to a class.
	code, body = c.do("PUT", "/api/classroom", teacher, map[string]any{"seatCount": 40})
	if code != http.StatusOK || body["seatCount"] != float64(40) {
		t.Fatalf("seat count = %d: %v", code, body)
	}
	if seats := body["seats"].([]any); len(seats) != 40 {
		t.Fatalf("seats after update = %d", len(seats))
	}
	code, body = c.do("PUT", "/api/classroom", teacher, map[string]any{"seatCount": 61})
	if code != http.StatusBadRequest || errorCode(body) != "invalid_seat_count" {
		t.Fatalf("bad seat count = %d / %s", code, errorCode(body))
	}

	code, body = c.do("PUT", "/api/classes/3", teacher, map[string]any{
		"name": "Class 03B", "grade": "Grade 8", "room": "Lab 3",
	})
	if code != http.StatusOK {
		t.Fatalf("update class = %d: %v", code, body)
	}
	if body["name"] != "Class 03B" || body["room"] != "Lab 3" || body["grade"] != "Grade 8" {
		t.Fatalf("updated class = %v", body)
	}

	code, body = c.do("PUT", "/api/classes/3", teacher, map[string]any{"name": "Class 02"})
	if code != http.StatusConflict || errorCode(body) != "class_exists" {
		t.Fatalf("duplicate class name = %d / %s", code, errorCode(body))
	}

	code, body = c.do("PUT", "/api/classes/3", teacher, map[string]any{"name": ""})
	if code != http.StatusBadRequest || errorCode(body) != "invalid_name" {
		t.Fatalf("empty class name = %d / %s", code, errorCode(body))
	}

	code, body = c.do("PUT", "/api/classes/99", teacher, map[string]any{"name": "Missing"})
	if code != http.StatusNotFound || errorCode(body) != "class_not_found" {
		t.Fatalf("missing class = %d / %s", code, errorCode(body))
	}

	code, body = c.do("GET", "/api/machines", teacher, nil)
	if code != http.StatusOK || listLen(body["machines"]) != 60 {
		t.Fatalf("machines = %d: %v", code, body["machines"])
	}

	code, body = c.do("POST", "/api/classes", "", map[string]any{"name": "Class 05"})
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
	code, body := c.do("POST", "/api/guides", teacher, map[string]any{
		"title": "Guide 01", "blocks": json.RawMessage(blocks),
	})
	if code != http.StatusOK {
		t.Fatalf("create guide = %d: %v", code, body)
	}
	guideID := int64(body["id"].(float64))

	code, body = c.do("POST", "/api/guides", teacher, map[string]any{
		"title": "Bad", "blocks": json.RawMessage(`[{"kind":"nope"}]`),
	})
	if code != http.StatusBadRequest || errorCode(body) != "invalid_blocks" {
		t.Fatalf("invalid blocks = %d / %s", code, errorCode(body))
	}

	code, body = c.do("POST", fmt.Sprintf("/api/guides/%d/publish", guideID), teacher, map[string]any{})
	if code != http.StatusConflict || errorCode(body) != "lesson_inactive" {
		t.Fatalf("publish without lesson = %d / %s", code, errorCode(body))
	}

	if code, _ := c.do("POST", "/api/classroom/lesson/start", teacher, nil); code != http.StatusOK {
		t.Fatalf("start lesson = %d", code)
	}
	code, body = c.do("POST", fmt.Sprintf("/api/guides/%d/publish", guideID), teacher, map[string]any{})
	if code != http.StatusOK {
		t.Fatalf("publish guide = %d: %v", code, body)
	}

	code, body = c.do("PUT", fmt.Sprintf("/api/guides/%d", guideID), teacher, map[string]any{
		"title": "Guide 01 edited", "blocks": json.RawMessage(blocks),
	})
	if code != http.StatusConflict || errorCode(body) != "guide_locked" {
		t.Fatalf("edit archived = %d / %s", code, errorCode(body))
	}

	code, body = c.do("POST", fmt.Sprintf("/api/guides/%d/clone", guideID), teacher, nil)
	if code != http.StatusOK || body["status"] != "draft" {
		t.Fatalf("clone guide = %d: %v", code, body)
	}

	studentToken, _ := c.registerOK(teacher, "Guide Student", "demo", 3)

	code, body = c.do("GET", "/api/guides", studentToken, nil)
	if code != http.StatusOK || listLen(body["guides"]) != 1 {
		t.Fatalf("student guides = %d: %v", code, body)
	}
	assignmentID := int64(body["guides"].([]any)[0].(map[string]any)["id"].(float64))

	code, body = c.do("GET", fmt.Sprintf("/api/guides/assignments/%d", assignmentID), studentToken, nil)
	if code != http.StatusOK {
		t.Fatalf("assignment detail = %d: %v", code, body)
	}
	firstBlock := body["blocks"].([]any)[1].(map[string]any)
	if _, ok := firstBlock["answer"]; ok {
		t.Fatalf("answer leaked to student: %v", firstBlock)
	}
	choiceBlock := body["blocks"].([]any)[2].(map[string]any)
	if _, ok := choiceBlock["correct"]; ok {
		t.Fatalf("correct leaked to student: %v", choiceBlock)
	}

	code, body = c.do("POST", fmt.Sprintf("/api/guides/assignments/%d/answer", assignmentID), studentToken, map[string]any{
		"blockIndex": 0, "answer": "ok",
	})
	if code != http.StatusOK || body["correct"] != true || body["blockIndex"] != float64(1) {
		t.Fatalf("answer text = %d: %v", code, body)
	}
	code, body = c.do("POST", fmt.Sprintf("/api/guides/assignments/%d/answer", assignmentID), studentToken, map[string]any{
		"blockIndex": 1, "answer": "wrong",
	})
	if code != http.StatusOK || body["correct"] != false || body["blockIndex"] != float64(1) {
		t.Fatalf("answer wrong = %d: %v", code, body)
	}
	code, body = c.do("POST", fmt.Sprintf("/api/guides/assignments/%d/answer", assignmentID), studentToken, map[string]any{
		"blockIndex": 1, "answer": "photosynthesis",
	})
	if code != http.StatusOK || body["correct"] != true || body["blockIndex"] != float64(2) {
		t.Fatalf("answer fill = %d: %v", code, body)
	}
	code, body = c.do("POST", fmt.Sprintf("/api/guides/assignments/%d/answer", assignmentID), studentToken, map[string]any{
		"blockIndex": 2, "answer": 1,
	})
	if code != http.StatusOK || body["correct"] != true || body["completed"] != true {
		t.Fatalf("answer choice = %d: %v", code, body)
	}

	code, body = c.do("POST", fmt.Sprintf("/api/guides/assignments/%d/submit", assignmentID), studentToken, nil)
	if code != http.StatusOK {
		t.Fatalf("submit guide = %d: %v", code, body)
	}
	code, body = c.do("GET", "/api/guides", studentToken, nil)
	item := body["guides"].([]any)[0].(map[string]any)
	if item["completed"] != true || item["submittedAt"] == "" {
		t.Fatalf("submitted guide = %v", item)
	}

	code, body = c.do("GET", "/api/guides/assignments/999", studentToken, nil)
	if code != http.StatusNotFound {
		t.Fatalf("missing assignment = %d: %v", code, body)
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
	code, body := c.do("POST", "/api/quizzes", teacher, map[string]any{
		"title": "Quiz 01", "modules": json.RawMessage(modules),
	})
	if code != http.StatusOK {
		t.Fatalf("create quiz = %d: %v", code, body)
	}
	quizID := int64(body["id"].(float64))

	code, body = c.do("POST", "/api/quizzes", teacher, map[string]any{
		"title": "Bad", "modules": json.RawMessage(`[{"kind":"fill","pattern":"["}]`),
	})
	if code != http.StatusBadRequest || errorCode(body) != "invalid_modules" {
		t.Fatalf("invalid modules = %d / %s", code, errorCode(body))
	}

	code, body = c.do("POST", fmt.Sprintf("/api/quizzes/%d/publish", quizID), teacher, map[string]any{})
	if code != http.StatusConflict || errorCode(body) != "lesson_inactive" {
		t.Fatalf("publish without lesson = %d / %s", code, errorCode(body))
	}

	if code, _ := c.do("POST", "/api/classroom/lesson/start", teacher, nil); code != http.StatusOK {
		t.Fatalf("start lesson = %d", code)
	}
	code, body = c.do("POST", fmt.Sprintf("/api/quizzes/%d/publish", quizID), teacher, map[string]any{})
	if code != http.StatusOK {
		t.Fatalf("publish quiz = %d: %v", code, body)
	}

	studentToken, _ := c.registerOK(teacher, "Quiz Student", "demo", 4)

	code, body = c.do("GET", "/api/quizzes", studentToken, nil)
	if code != http.StatusOK || listLen(body["quizzes"]) != 1 {
		t.Fatalf("student quizzes = %d: %v", code, body)
	}
	assignmentID := int64(body["quizzes"].([]any)[0].(map[string]any)["id"].(float64))

	code, body = c.do("GET", fmt.Sprintf("/api/quizzes/assignments/%d", assignmentID), studentToken, nil)
	if code != http.StatusOK {
		t.Fatalf("quiz detail = %d: %v", code, body)
	}
	fill := body["modules"].([]any)[1].(map[string]any)
	if _, ok := fill["answer"]; ok {
		t.Fatalf("answer leaked: %v", fill)
	}
	regexFill := body["modules"].([]any)[2].(map[string]any)
	if _, ok := regexFill["pattern"]; ok {
		t.Fatalf("pattern leaked: %v", regexFill)
	}

	code, body = c.do("POST", fmt.Sprintf("/api/quizzes/assignments/%d/progress", assignmentID), studentToken,
		map[string]any{"answers": "not-an-object"})
	if code != http.StatusBadRequest || errorCode(body) != "invalid_answers" {
		t.Fatalf("invalid answers = %d / %s", code, errorCode(body))
	}

	answers := map[string]any{"0": 1, "1": "HELLO", "2": "123", "3": false}
	code, body = c.do("POST", fmt.Sprintf("/api/quizzes/assignments/%d/progress", assignmentID), studentToken,
		map[string]any{"answers": answers})
	if code != http.StatusOK {
		t.Fatalf("save answers = %d: %v", code, body)
	}

	code, body = c.do("POST", fmt.Sprintf("/api/quizzes/assignments/%d/submit", assignmentID), studentToken, nil)
	if code != http.StatusOK || body["score"] != float64(75) || body["correct"] != float64(3) {
		t.Fatalf("submit quiz = %d: %v", code, body)
	}

	code, body = c.do("GET", "/api/quizzes", studentToken, nil)
	item := body["quizzes"].([]any)[0].(map[string]any)
	if item["score"] != float64(75) || item["submittedAt"] == "" {
		t.Fatalf("submitted quiz = %v", item)
	}

	code, body = c.do("POST", fmt.Sprintf("/api/quizzes/assignments/%d/progress", assignmentID), studentToken,
		map[string]any{"answers": map[string]any{"0": 0}})
	if code != http.StatusConflict || errorCode(body) != "quiz_submitted" {
		t.Fatalf("progress after submit = %d / %s", code, errorCode(body))
	}
}

func TestTypingFlow(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()

	code, body := c.do("POST", "/api/typing/articles", teacher, map[string]any{
		"title": "Article 01", "body": "hello world", "language": "en",
	})
	if code != http.StatusOK {
		t.Fatalf("create article = %d: %v", code, body)
	}
	articleID := int64(body["id"].(float64))

	code, body = c.do("POST", "/api/typing/sessions", teacher, map[string]any{
		"articleId": articleID, "mode": "fixed", "durationMinutes": 5,
	})
	if code != http.StatusOK {
		t.Fatalf("start typing = %d: %v", code, body)
	}
	sessionID := int64(body["id"].(float64))

	studentToken, _ := c.registerOK(teacher, "Typing Student", "demo", 6)
	code, body = c.do("GET", "/api/typing/articles", studentToken, nil)
	if code != http.StatusOK || listLen(body["articles"]) != 1 {
		t.Fatalf("student articles = %d: %v", code, body)
	}
	code, body = c.do("GET", "/api/typing", studentToken, nil)
	if code != http.StatusOK || body["active"] != true {
		t.Fatalf("current typing = %d: %v", code, body)
	}
	if body["article"].(map[string]any)["title"] != "Article 01" {
		t.Fatalf("typing article = %v", body["article"])
	}

	code, body = c.do("POST", "/api/typing/results", studentToken, map[string]any{
		"sessionId": sessionID, "correct": 50, "errors": 2, "elapsedMs": 60000,
	})
	if code != http.StatusConflict || errorCode(body) != "lesson_inactive" {
		t.Fatalf("result without lesson = %d / %s", code, errorCode(body))
	}

	if code, _ := c.do("POST", "/api/classroom/lesson/start", teacher, nil); code != http.StatusOK {
		t.Fatalf("start lesson = %d", code)
	}
	code, body = c.do("POST", "/api/typing/results", studentToken, map[string]any{
		"sessionId": sessionID, "correct": 50, "errors": 2, "elapsedMs": 60000,
	})
	if code != http.StatusOK || body["wpm"] != float64(10) {
		t.Fatalf("save result = %d: %v", code, body)
	}

	code, body = c.do("GET", fmt.Sprintf("/api/typing/sessions/%d/results", sessionID), teacher, nil)
	if code != http.StatusOK || listLen(body["results"]) != 1 {
		t.Fatalf("typing results = %d: %v", code, body)
	}

	code, body = c.do("PUT", fmt.Sprintf("/api/typing/sessions/%d/allow", sessionID), teacher, map[string]any{"allowed": false})
	if code != http.StatusOK {
		t.Fatalf("lock typing = %d: %v", code, body)
	}
	code, body = c.do("GET", "/api/typing", studentToken, nil)
	if body["session"].(map[string]any)["allowed"] != false {
		t.Fatalf("locked session = %v", body["session"])
	}

	code, body = c.do("POST", fmt.Sprintf("/api/typing/sessions/%d/stop", sessionID), teacher, nil)
	if code != http.StatusOK {
		t.Fatalf("stop typing = %d: %v", code, body)
	}
	code, body = c.do("GET", "/api/typing", studentToken, nil)
	if body["active"] != false {
		t.Fatalf("stopped session = %v", body)
	}
}

func TestQuickResponseFlow(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()
	studentToken, _ := c.registerOK(teacher, "Quick Student", "demo", 4)

	code, body := c.do("POST", "/api/quick-response", teacher, map[string]any{
		"question": "Pick B", "options": []string{"A", "B", "C"}, "correctIndex": 1, "durationSeconds": 60,
	})
	if code != http.StatusConflict || errorCode(body) != "lesson_inactive" {
		t.Fatalf("start without lesson = %d / %s", code, errorCode(body))
	}

	if code, _ := c.do("POST", "/api/classroom/lesson/start", teacher, nil); code != http.StatusOK {
		t.Fatalf("start lesson = %d", code)
	}

	code, body = c.do("POST", "/api/quick-response", teacher, map[string]any{
		"question": "Pick B", "options": []string{"A", "B", "C"}, "correctIndex": 1, "durationSeconds": 60,
	})
	if code != http.StatusOK {
		t.Fatalf("start quick response = %d: %v", code, body)
	}
	response := body["response"].(map[string]any)
	id := int64(response["id"].(float64))

	code, body = c.do("GET", "/api/quick-response", studentToken, nil)
	studentView := body["response"].(map[string]any)
	if code != http.StatusOK || studentView["question"] != "Pick B" {
		t.Fatalf("student quick response = %d: %v", code, body)
	}
	if _, leaked := studentView["correctIndex"]; leaked {
		t.Fatalf("correct index leaked before the end: %v", studentView)
	}

	code, body = c.do("POST", fmt.Sprintf("/api/quick-response/%d/answer", id), studentToken, map[string]any{"optionIndex": 1})
	if code != http.StatusOK || body["selected"] != float64(1) {
		t.Fatalf("answer = %d: %v", code, body)
	}
	code, body = c.do("POST", fmt.Sprintf("/api/quick-response/%d/answer", id), studentToken, map[string]any{"optionIndex": 2})
	if code != http.StatusConflict || errorCode(body) != "already_answered" {
		t.Fatalf("second answer = %d / %s", code, errorCode(body))
	}

	code, body = c.do("GET", "/api/quick-response", teacher, nil)
	teacherView := body["response"].(map[string]any)
	counts := teacherView["counts"].([]any)
	if code != http.StatusOK || int(counts[1].(float64)) != 1 || len(teacherView["answers"].([]any)) != 1 {
		t.Fatalf("teacher quick response = %d: %v", code, body)
	}

	code, body = c.do("POST", fmt.Sprintf("/api/quick-response/%d/end", id), teacher, nil)
	if code != http.StatusOK || body["response"].(map[string]any)["status"] != "ended" {
		t.Fatalf("end quick response = %d: %v", code, body)
	}

	code, body = c.do("GET", "/api/quick-response", studentToken, nil)
	studentView = body["response"].(map[string]any)
	if code != http.StatusOK || studentView["result"] != "correct" || studentView["correctIndex"] != float64(1) {
		t.Fatalf("student result = %d: %v", code, body)
	}

	code, body = c.do("POST", fmt.Sprintf("/api/quick-response/%d/answer", id), studentToken, map[string]any{"optionIndex": 0})
	if code != http.StatusConflict || errorCode(body) != "response_closed" {
		t.Fatalf("answer after end = %d / %s", code, errorCode(body))
	}
}

func TestEnrollmentRequests(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()

	status, body := c.do("POST", "/api/enrollment/request", "", map[string]any{
		"hostname": "NEW-PC", "fingerprint": "fp-new",
	})
	if status != http.StatusOK {
		t.Fatalf("enrollment request = %d: %v", status, body)
	}
	requestID := int64(body["id"].(float64))

	status, body = c.do("POST", "/api/enrollment/request", "", map[string]any{
		"hostname": "NEW-PC", "fingerprint": "fp-new",
	})
	if status != http.StatusOK || int64(body["id"].(float64)) != requestID {
		t.Fatalf("duplicate request = %d: %v", status, body)
	}

	_, body = c.do("GET", "/api/classroom", teacher, nil)
	if listLen(body["enrollmentRequests"]) != 1 {
		t.Fatalf("pending requests = %v", body["enrollmentRequests"])
	}

	c.setHostname(teacher, 3, "OLD-PC")
	status, body = c.do("POST", fmt.Sprintf("/api/enrollment/requests/%d/approve", requestID), teacher, map[string]any{"seat": 3})
	if status != http.StatusOK {
		t.Fatalf("approve request = %d: %v", status, body)
	}

	status, body = c.do("GET", "/api/machines", teacher, nil)
	seat3 := body["machines"].([]any)[2].(map[string]any)
	if seat3["hostname"] != "NEW-PC" || seat3["fingerprint"] != "fp-new" {
		t.Fatalf("approved mapping = %v", seat3)
	}

	_, body = c.do("GET", "/api/classroom", teacher, nil)
	if listLen(body["enrollmentRequests"]) != 0 {
		t.Fatalf("requests should be empty after approval: %v", body["enrollmentRequests"])
	}

	enroll := c.createCode(teacher)
	status, body = c.register(enroll, "New Student", "secret", "NEW-PC", "fp-new")
	if status != http.StatusOK {
		t.Fatalf("register approved machine = %d: %v", status, body)
	}

	status, body = c.do("POST", "/api/enrollment/request", "", map[string]any{
		"hostname": "OTHER-PC", "fingerprint": "fp-other",
	})
	otherID := int64(body["id"].(float64))
	status, body = c.do("POST", fmt.Sprintf("/api/enrollment/requests/%d/reject", otherID), teacher, nil)
	if status != http.StatusOK {
		t.Fatalf("reject request = %d: %v", status, body)
	}
	status, body = c.do("POST", fmt.Sprintf("/api/enrollment/requests/%d/approve", otherID), teacher, map[string]any{"seat": 4})
	if status != http.StatusConflict || errorCode(body) != "request_resolved" {
		t.Fatalf("approve rejected request = %d / %s", status, errorCode(body))
	}

	status, _ = c.do("POST", fmt.Sprintf("/api/enrollment/requests/%d/approve", requestID), "", map[string]any{"seat": 2})
	if status != http.StatusUnauthorized {
		t.Fatalf("anonymous approve = %d", status)
	}
}

func TestMessagingFlow(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()

	studentToken, studentBody := c.registerOK(teacher, "Msg Student", "demo", 7)
	studentID := int64(studentBody["user"].(map[string]any)["id"].(float64))
	otherToken, _ := c.registerOK(teacher, "Other Student", "demo", 8)

	code, body := c.do("POST", "/api/messages", studentToken, map[string]any{"body": "Hello teacher"})
	if code != http.StatusOK {
		t.Fatalf("student message = %d: %v", code, body)
	}

	code, body = c.do("GET", "/api/messages", teacher, nil)
	if code != http.StatusOK || listLen(body["threads"]) != 2 {
		t.Fatalf("threads = %d: %v", code, body)
	}
	unread := 0
	for _, raw := range body["threads"].([]any) {
		thread := raw.(map[string]any)
		if int64(thread["studentId"].(float64)) == studentID {
			unread = int(thread["unread"].(float64))
		}
	}
	if unread != 1 {
		t.Fatalf("unread = %d", unread)
	}

	code, body = c.do("GET", fmt.Sprintf("/api/messages?studentId=%d", studentID), teacher, nil)
	if code != http.StatusOK || listLen(body["messages"]) != 1 {
		t.Fatalf("thread messages = %d: %v", code, body)
	}

	code, body = c.do("POST", "/api/messages", teacher, map[string]any{"studentId": studentID, "body": "Hello student"})
	if code != http.StatusOK {
		t.Fatalf("teacher message = %d: %v", code, body)
	}

	code, body = c.do("GET", "/api/messages", studentToken, nil)
	if code != http.StatusOK || listLen(body["messages"]) != 2 {
		t.Fatalf("student thread = %d: %v", code, body)
	}

	code, body = c.do("POST", "/api/messages", teacher, map[string]any{
		"studentId": studentID, "attachmentName": "note.txt", "attachmentData": "aGVsbG8=",
	})
	if code != http.StatusOK {
		t.Fatalf("attachment message = %d: %v", code, body)
	}
	messageID := int64(body["id"].(float64))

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

	code, body = c.do("PUT", fmt.Sprintf("/api/students/%d/mute", studentID), teacher, map[string]any{"minutes": 5, "reason": "noise"})
	if code != http.StatusOK {
		t.Fatalf("mute = %d: %v", code, body)
	}
	code, body = c.do("POST", "/api/messages", studentToken, map[string]any{"body": "muted?"})
	if code != http.StatusForbidden || errorCode(body) != "muted" {
		t.Fatalf("muted message = %d / %s", code, errorCode(body))
	}
	code, body = c.do("DELETE", fmt.Sprintf("/api/students/%d/mute", studentID), teacher, nil)
	if code != http.StatusOK {
		t.Fatalf("unmute = %d: %v", code, body)
	}
	code, body = c.do("POST", "/api/messages", studentToken, map[string]any{"body": "after mute"})
	if code != http.StatusOK {
		t.Fatalf("message after mute = %d: %v", code, body)
	}

	code, body = c.do("POST", "/api/messages", studentToken, map[string]any{"body": "  "})
	if code != http.StatusBadRequest || errorCode(body) != "empty_message" {
		t.Fatalf("empty message = %d / %s", code, errorCode(body))
	}
}

func TestAdminManagement(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()

	studentToken, studentBody := c.registerOK(teacher, "Manage Student", "demo", 9)
	studentID := int64(studentBody["user"].(map[string]any)["id"].(float64))

	status, body := c.do("POST", "/api/classes", teacher, map[string]any{"name": "Class 09"})
	if status != http.StatusOK {
		t.Fatalf("create class = %d: %v", status, body)
	}
	classID := int64(body["id"].(float64))

	status, body = c.do("PUT", fmt.Sprintf("/api/students/%d/placement", studentID), teacher,
		map[string]any{"classId": classID, "seat": 5})
	if status != http.StatusOK {
		t.Fatalf("move student = %d: %v", status, body)
	}
	if status, _ := c.do("GET", "/api/me", studentToken, nil); status != http.StatusUnauthorized {
		t.Fatalf("moved student session = %d", status)
	}

	status, body = c.do("GET", "/api/export", teacher, nil)
	if status != http.StatusOK || len(body["classes"].([]any)) != 3 {
		t.Fatalf("export = %d: %v", status, body["classes"])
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
		status, _ = c.do("POST", "/api/auth/login", "", map[string]any{
			"role": "teacher", "username": "teacher", "password": "wrong",
		})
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
	if code, body := c.do("POST", "/api/classroom/lesson/start", teacher, nil); code != http.StatusOK {
		t.Fatalf("start lesson = %d: %v", code, body)
	}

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
	if code, body := c.do("POST", "/api/classroom/lesson/end", teacher, nil); code != http.StatusOK {
		t.Fatalf("end lesson = %d: %v", code, body)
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
		if line == "event: lesson.ended" {
			live = true
		}
	}
	if !live {
		t.Fatalf("did not receive live lesson.ended event")
	}
}

package api_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"testing"
)

func (c *client) upload(path, token, filename string, content []byte) (int, map[string]any) {
	c.t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		c.t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		c.t.Fatalf("write form file: %v", err)
	}
	if err := writer.Close(); err != nil {
		c.t.Fatalf("close form: %v", err)
	}
	req, err := http.NewRequest("POST", c.base+path, &buf)
	if err != nil {
		c.t.Fatalf("new upload request: %v", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatalf("POST %s: %v", path, err)
	}
	defer resp.Body.Close()
	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil && err != io.EOF {
		c.t.Fatalf("decode upload %s: %v", path, err)
	}
	return resp.StatusCode, payload
}

func (c *client) download(path, token string) (int, []byte) {
	c.t.Helper()
	req, err := http.NewRequest("GET", c.base+path, nil)
	if err != nil {
		c.t.Fatalf("new download request: %v", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatalf("GET %s: %v", path, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		c.t.Fatalf("read download %s: %v", path, err)
	}
	return resp.StatusCode, body
}

func findHomework(list []any, id int64) map[string]any {
	for _, raw := range list {
		item := raw.(map[string]any)
		if int64(item["id"].(float64)) == id {
			return item
		}
	}
	return nil
}

func TestHomeworkFlow(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()
	student, _ := c.registerOK(teacher, "Homework Student", "demo", 1)
	other, _ := c.registerOK(teacher, "Second Student", "demo", 2)

	code, body := c.do("POST", "/api/homework", teacher, map[string]any{"title": "Essay"})
	if code != http.StatusOK {
		t.Fatalf("create homework = %d: %v", code, body)
	}
	homeworkID := int64(body["id"].(float64))
	if body["status"] != "open" {
		t.Fatalf("created homework = %v", body)
	}

	code, body = c.do("POST", "/api/homework", teacher, map[string]any{"title": "Second"})
	if code != http.StatusOK {
		t.Fatalf("second homework = %d: %v", code, body)
	}

	code, body = c.do("PUT", "/api/settings", teacher, map[string]any{"homeworkMaxSizeMb": 1})
	if code != http.StatusOK || body["homeworkMaxSizeMb"] != float64(1) {
		t.Fatalf("submission limit = %d: %v", code, body)
	}
	code, body = c.do("PUT", "/api/settings", teacher, map[string]any{"homeworkMaxSizeMb": 101})
	if code != http.StatusBadRequest || errorCode(body) != "invalid_max_size" {
		t.Fatalf("invalid max size = %d / %s", code, errorCode(body))
	}

	code, body = c.do("GET", "/api/homework", teacher, nil)
	if code != http.StatusOK || len(body["homework"].([]any)) != 2 {
		t.Fatalf("teacher homework list = %d: %v", code, body)
	}

	code, body = c.do("GET", "/api/homework", student, nil)
	if code != http.StatusOK {
		t.Fatalf("student homework list = %d: %v", code, body)
	}
	if len(body["homework"].([]any)) != 2 || body["freeSubmission"] != nil {
		t.Fatalf("student homework list = %v", body)
	}

	tooLarge := bytes.Repeat([]byte("x"), (1<<20)+1)
	code, body = c.upload(fmt.Sprintf("/api/homework/%d/submit", homeworkID), student, "big.txt", tooLarge)
	if code != http.StatusRequestEntityTooLarge || errorCode(body) != "file_too_large" {
		t.Fatalf("oversize upload = %d / %s", code, errorCode(body))
	}

	content := []byte("hello homework")
	code, body = c.upload(fmt.Sprintf("/api/homework/%d/submit", homeworkID), student, "essay.txt", content)
	if code != http.StatusOK {
		t.Fatalf("upload = %d: %v", code, body)
	}
	submissionID := int64(body["id"].(float64))

	code, body = c.do("GET", "/api/homework", student, nil)
	if code != http.StatusOK {
		t.Fatalf("student list after submit = %d: %v", code, body)
	}
	found := findHomework(body["homework"].([]any), homeworkID)
	if found == nil || found["submitted"] != true || found["submission"].(map[string]any)["filename"] != "essay.txt" {
		t.Fatalf("student submission state = %v", found)
	}

	code, body = c.do("GET", fmt.Sprintf("/api/homework/%d/submissions", homeworkID), teacher, nil)
	if code != http.StatusOK {
		t.Fatalf("teacher submissions = %d: %v", code, body)
	}
	var submitted bool
	for _, raw := range body["submissions"].([]any) {
		item := raw.(map[string]any)
		if item["studentName"] == "Homework Student" {
			submitted = item["submitted"] == true && int64(item["submissionId"].(float64)) == submissionID
		}
	}
	if !submitted {
		t.Fatalf("teacher did not see the submission: %v", body)
	}

	code, downloaded := c.download(fmt.Sprintf("/api/homework/submissions/%d/file", submissionID), teacher)
	if code != http.StatusOK || !bytes.Equal(downloaded, content) {
		t.Fatalf("teacher download = %d: %q", code, downloaded)
	}
	code, downloaded = c.download(fmt.Sprintf("/api/homework/submissions/%d/file", submissionID), student)
	if code != http.StatusOK || !bytes.Equal(downloaded, content) {
		t.Fatalf("student download = %d: %q", code, downloaded)
	}
	code, _ = c.download(fmt.Sprintf("/api/homework/submissions/%d/file", submissionID), other)
	if code != http.StatusNotFound {
		t.Fatalf("other student download = %d", code)
	}
	code, _ = c.download(fmt.Sprintf("/api/homework/submissions/%d/file", submissionID), "")
	if code != http.StatusUnauthorized {
		t.Fatalf("anonymous download = %d", code)
	}

	code, body = c.do("PUT", fmt.Sprintf("/api/homework/%d", homeworkID), teacher, map[string]any{"status": "closed"})
	if code != http.StatusOK || body["status"] != "closed" {
		t.Fatalf("close homework = %d: %v", code, body)
	}
	code, body = c.upload(fmt.Sprintf("/api/homework/%d/submit", homeworkID), student, "late.txt", content)
	if code != http.StatusConflict || errorCode(body) != "homework_closed" {
		t.Fatalf("closed upload = %d / %s", code, errorCode(body))
	}
	code, _ = c.download(fmt.Sprintf("/api/homework/submissions/%d/file", submissionID), student)
	if code != http.StatusOK {
		t.Fatalf("closed homework download = %d", code)
	}

	code, body = c.do("POST", "/api/homework", student, map[string]any{"title": "Nope"})
	if code != http.StatusForbidden {
		t.Fatalf("student create = %d: %v", code, body)
	}
	code, body = c.do("DELETE", fmt.Sprintf("/api/homework/%d", homeworkID), student, nil)
	if code != http.StatusForbidden {
		t.Fatalf("student delete = %d: %v", code, body)
	}

	code, body = c.upload("/api/homework/submit", student, "free.txt", []byte("free"))
	if code != http.StatusOK {
		t.Fatalf("free upload = %d: %v", code, body)
	}
	code, body = c.upload("/api/homework/submit", student, "free2.txt", []byte("free two"))
	if code != http.StatusOK {
		t.Fatalf("free replace = %d: %v", code, body)
	}
	code, body = c.do("GET", "/api/homework", teacher, nil)
	free := body["freeSubmissions"].([]any)
	if code != http.StatusOK || len(free) != 1 || free[0].(map[string]any)["filename"] != "free2.txt" {
		t.Fatalf("teacher free submissions = %d: %v", code, body)
	}
	code, body = c.do("GET", "/api/homework", student, nil)
	if code != http.StatusOK || body["freeSubmission"].(map[string]any)["filename"] != "free2.txt" {
		t.Fatalf("student free submission = %d: %v", code, body)
	}

	code, body = c.do("DELETE", fmt.Sprintf("/api/homework/%d", homeworkID), teacher, nil)
	if code != http.StatusOK {
		t.Fatalf("delete homework = %d: %v", code, body)
	}
	code, _ = c.download(fmt.Sprintf("/api/homework/submissions/%d/file", submissionID), teacher)
	if code != http.StatusNotFound {
		t.Fatalf("deleted submission download = %d", code)
	}

	code, body = c.do("POST", "/api/classes", teacher, map[string]any{"name": "Homework Other"})
	if code != http.StatusOK {
		t.Fatalf("create other class = %d: %v", code, body)
	}
	otherClass := int64(body["id"].(float64))
	if code, _ := c.do("PUT", "/api/classroom", teacher, map[string]any{"classId": otherClass}); code != http.StatusOK {
		t.Fatalf("switch to other class = %d", code)
	}
	code, body = c.do("POST", "/api/homework", teacher, map[string]any{"title": "Other class work"})
	if code != http.StatusOK {
		t.Fatalf("create other homework = %d: %v", code, body)
	}
	otherHomework := int64(body["id"].(float64))
	if code, _ := c.do("PUT", "/api/classroom", teacher, map[string]any{"classId": 1}); code != http.StatusOK {
		t.Fatalf("switch back = %d", code)
	}
	code, body = c.studentLogin("", "Homework Student", "demo", "PC-01", "fp-01")
	if code != http.StatusOK {
		t.Fatalf("student re-login = %d: %v", code, body)
	}
	student = body["token"].(string)
	code, body = c.upload(fmt.Sprintf("/api/homework/%d/submit", otherHomework), student, "cross.txt", content)
	if code != http.StatusNotFound {
		t.Fatalf("cross-class upload = %d: %v", code, body)
	}
	code, body = c.do("GET", fmt.Sprintf("/api/homework?classId=%d", otherClass), teacher, nil)
	if code != http.StatusOK || findHomework(body["homework"].([]any), otherHomework) == nil {
		t.Fatalf("other class list = %d: %v", code, body)
	}
	if len(body["freeSubmissions"].([]any)) != 0 {
		t.Fatalf("free submissions leaked across classes: %v", body)
	}

	code, body = c.do("GET", "/api/homework", "", nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("anonymous homework list = %d: %v", code, body)
	}
}

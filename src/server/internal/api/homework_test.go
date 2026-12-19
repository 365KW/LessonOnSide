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

func (c *client) upload(path, token, filename string, content []byte) (int, jsonObj) {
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
	var payload map[string]json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil && err != io.EOF {
		c.t.Fatalf("decode upload %s: %v", path, err)
	}
	return resp.StatusCode, newJSONObj(c.t, payload)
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

func findHomework(list []jsonObj, id int64) *jsonObj {
	for index := range list {
		if list[index].integer("id") == id {
			return &list[index]
		}
	}
	return nil
}

func TestHomeworkFlow(t *testing.T) {
	c := newClient(t)
	teacher := c.loginTeacher()
	student, _ := c.registerOK(teacher, "Homework Student", "demo1234", 1)
	other, _ := c.registerOK(teacher, "Second Student", "demo1234", 2)

	code, body := c.do("POST", "/api/homework", teacher, request("title", "Essay"))
	if code != http.StatusOK {
		t.Fatalf("create homework = %d: %v", code, body)
	}
	homeworkID := body.integer("id")
	if body.str("status") != "open" {
		t.Fatalf("created homework = %v", body)
	}

	code, body = c.do("POST", "/api/homework", teacher, request("title", "Second"))
	if code != http.StatusOK {
		t.Fatalf("second homework = %d: %v", code, body)
	}

	code, body = c.do("PUT", "/api/settings", teacher, request("homeworkMaxSizeMb", 1))
	if code != http.StatusOK || body.num("homeworkMaxSizeMb") != float64(1) {
		t.Fatalf("submission limit = %d: %v", code, body)
	}
	code, body = c.do("PUT", "/api/settings", teacher, request("homeworkMaxSizeMb", 101))
	if code != http.StatusBadRequest || errorCode(body) != "invalid_max_size" {
		t.Fatalf("invalid max size = %d / %s", code, errorCode(body))
	}

	code, body = c.do("GET", "/api/homework", teacher, nil)
	if code != http.StatusOK || body.arrayLen("homework") != 2 {
		t.Fatalf("teacher homework list = %d: %v", code, body)
	}

	code, body = c.do("GET", "/api/homework", student, nil)
	if code != http.StatusOK {
		t.Fatalf("student homework list = %d: %v", code, body)
	}
	if body.arrayLen("homework") != 2 {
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
	submissionID := body.integer("id")

	code, body = c.do("GET", "/api/homework", student, nil)
	if code != http.StatusOK {
		t.Fatalf("student list after submit = %d: %v", code, body)
	}
	found := findHomework(body.objects("homework"), homeworkID)
	if found == nil || found.boolean("submitted") != true || found.obj("submission").str("filename") != "essay.txt" {
		t.Fatalf("student submission state = %v", found)
	}

	code, body = c.do("GET", fmt.Sprintf("/api/homework/%d/submissions", homeworkID), teacher, nil)
	if code != http.StatusOK {
		t.Fatalf("teacher submissions = %d: %v", code, body)
	}
	var submitted bool
	for _, raw := range body.objects("submissions") {
		item := raw
		if item.str("studentName") == "Homework Student" {
			submitted = item.boolean("submitted") == true && item.integer("submissionId") == submissionID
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

	code, body = c.do("PUT", fmt.Sprintf("/api/homework/%d", homeworkID), teacher, request("status", "closed"))
	if code != http.StatusOK || body.str("status") != "closed" {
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

	code, body = c.do("POST", "/api/homework", student, request("title", "Nope"))
	if code != http.StatusForbidden {
		t.Fatalf("student create = %d: %v", code, body)
	}
	code, body = c.do("DELETE", fmt.Sprintf("/api/homework/%d", homeworkID), student, nil)
	if code != http.StatusForbidden {
		t.Fatalf("student delete = %d: %v", code, body)
	}

	code, body = c.do("DELETE", fmt.Sprintf("/api/homework/%d", homeworkID), teacher, nil)
	if code != http.StatusOK {
		t.Fatalf("delete homework = %d: %v", code, body)
	}
	code, _ = c.download(fmt.Sprintf("/api/homework/submissions/%d/file", submissionID), teacher)
	if code != http.StatusNotFound {
		t.Fatalf("deleted submission download = %d", code)
	}

	code, body = c.do("POST", "/api/classes", teacher, request("name", "Homework Other"))
	if code != http.StatusOK {
		t.Fatalf("create other class = %d: %v", code, body)
	}
	otherClass := body.integer("id")
	if code, _ := c.do("PUT", "/api/classroom", teacher, request("classId", otherClass)); code != http.StatusOK {
		t.Fatalf("switch to other class = %d", code)
	}
	code, body = c.do("POST", "/api/homework", teacher, request("title", "Other class work"))
	if code != http.StatusOK {
		t.Fatalf("create other homework = %d: %v", code, body)
	}
	otherHomework := body.integer("id")
	if code, _ := c.do("PUT", "/api/classroom", teacher, request("classId", 1)); code != http.StatusOK {
		t.Fatalf("switch back = %d", code)
	}
	code, body = c.studentLogin("", "Homework Student", "demo1234", "PC-01", "fp-01")
	if code != http.StatusOK {
		t.Fatalf("student re-login = %d: %v", code, body)
	}
	student = body.str("token")
	code, body = c.upload(fmt.Sprintf("/api/homework/%d/submit", otherHomework), student, "cross.txt", content)
	if code != http.StatusNotFound {
		t.Fatalf("cross-class upload = %d: %v", code, body)
	}
	code, body = c.do("GET", fmt.Sprintf("/api/homework?classId=%d", otherClass), teacher, nil)
	if code != http.StatusOK || findHomework(body.objects("homework"), otherHomework) == nil {
		t.Fatalf("other class list = %d: %v", code, body)
	}
	code, body = c.do("GET", "/api/homework", "", nil)
	if code != http.StatusUnauthorized {
		t.Fatalf("anonymous homework list = %d: %v", code, body)
	}
}

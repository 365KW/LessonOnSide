package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

const maxModulesJSON = 1 << 20

type quizInfo struct {
	ID        int64           `json:"id"`
	Title     string          `json:"title"`
	Status    string          `json:"status"`
	Version   int             `json:"version"`
	Modules   json.RawMessage `json:"modules,omitempty"`
	UpdatedAt string          `json:"updatedAt"`
}

type quizListItem struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	Status      string `json:"status"`
	Version     int    `json:"version"`
	UpdatedAt   string `json:"updatedAt"`
	ModuleCount int    `json:"moduleCount"`
}

type quizRequest struct {
	Title   string          `json:"title"`
	Modules json.RawMessage `json:"modules"`
}

type publishQuizRequest struct {
	StudentIDs []int64 `json:"studentIds"`
}

type quizProgressRequest struct {
	Answers json.RawMessage `json:"answers"`
}

type quizListResponse struct {
	Quizzes []quizListItem `json:"quizzes"`
}

type quizResultListResponse struct {
	Results []quizResultItem `json:"results"`
}

type quizAssignedEvent struct {
	QuizID  int64 `json:"quizId"`
	ClassID int64 `json:"classId"`
	Count   int   `json:"count"`
}

type quizAssignResponse struct {
	OK          bool `json:"ok"`
	Assignments int  `json:"assignments"`
}

type studentQuizItem struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	AssignedAt  string `json:"assignedAt"`
	ModuleCount int    `json:"moduleCount"`
	SubmittedAt string `json:"submittedAt"`
	Score       *int64 `json:"score,omitempty"`
}

type studentQuizListResponse struct {
	Quizzes []studentQuizItem `json:"quizzes"`
}

type quizAssignmentDetail struct {
	ID          int64                        `json:"id"`
	Title       string                       `json:"title"`
	Modules     []map[string]json.RawMessage `json:"modules"`
	Answers     map[string]json.RawMessage   `json:"answers"`
	SubmittedAt string                       `json:"submittedAt"`
	Score       *int64                       `json:"score,omitempty"`
}

type quizAlreadySubmittedResponse struct {
	OK          bool   `json:"ok"`
	SubmittedAt string `json:"submittedAt"`
	Score       *int64 `json:"score,omitempty"`
}

type quizSubmitResponse struct {
	OK          bool   `json:"ok"`
	Score       int    `json:"score"`
	Correct     int    `json:"correct"`
	Total       int    `json:"total"`
	SubmittedAt string `json:"submittedAt"`
}

type quizSubmittedEvent struct {
	AssignmentID int64 `json:"assignmentId"`
	StudentID    int64 `json:"studentId"`
	Score        int   `json:"score"`
}

func validateQuizModules(raw json.RawMessage) error {
	if len(raw) == 0 || len(raw) > maxModulesJSON {
		return errors.New("modules are required and must be under 1 MB")
	}
	var modules []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &modules); err != nil {
		return errors.New("modules must be a JSON array")
	}
	if len(modules) == 0 || len(modules) > 200 {
		return errors.New("modules must contain 1 to 200 questions")
	}
	for index, module := range modules {
		kind, _ := rawJSONString(module["kind"])
		switch kind {
		case "choice":
			options, _ := rawJSONArray(module["options"])
			correct, ok := rawJSONFloat(module["correct"])
			if len(options) < 2 || !ok || correct != float64(int(correct)) || int(correct) < 0 || int(correct) >= len(options) {
				return fmt.Errorf("question %d needs two options and a valid correct option", index+1)
			}
		case "multi":
			options, _ := rawJSONArray(module["options"])
			correct, _ := rawJSONArray(module["correct"])
			if len(options) < 2 || len(correct) == 0 {
				return fmt.Errorf("question %d needs two options and at least one correct option", index+1)
			}
			for _, value := range correct {
				n, ok := rawJSONFloat(value)
				if !ok || n != float64(int(n)) || int(n) < 0 || int(n) >= len(options) {
					return fmt.Errorf("question %d has an invalid correct option", index+1)
				}
			}
		case "judge":
			if _, ok := rawJSONBool(module["correct"]); !ok {
				return fmt.Errorf("question %d needs a boolean answer", index+1)
			}
		case "fill":
			title, _ := rawJSONString(module["title"])
			blanks, _ := rawJSONArray(module["blanks"])
			if len(blanks) > 0 {
				known := map[int]bool{}
				for _, raw := range blanks {
					blank, ok := rawJSONObject(raw)
					if !ok {
						return fmt.Errorf("question %d has an invalid blank", index+1)
					}
					idValue, ok := rawJSONFloat(blank["id"])
					if !ok || idValue != float64(int(idValue)) || idValue <= 0 {
						return fmt.Errorf("question %d has an invalid blank id", index+1)
					}
					id := int(idValue)
					answers, ok := rawJSONArray(blank["answers"])
					hasAnswer := false
					for _, value := range answers {
						if text, ok := rawJSONString(value); ok && strings.TrimSpace(text) != "" {
							hasAnswer = true
						}
					}
					if !ok || !hasAnswer {
						return fmt.Errorf("question %d blank %d needs an answer", index+1, id)
					}
					if !strings.Contains(title, fmt.Sprintf("{%d}", id)) {
						return fmt.Errorf("question %d blank %d is not used in the prompt", index+1, id)
					}
					known[id] = true
				}
				for _, id := range promptBlankIDs(title) {
					if !known[id] {
						return fmt.Errorf("question %d blank %d has no answer", index+1, id)
					}
				}
				break
			}
			answer, _ := rawJSONString(module["answer"])
			pattern, _ := rawJSONString(module["pattern"])
			if strings.TrimSpace(answer) == "" && strings.TrimSpace(pattern) == "" {
				return fmt.Errorf("question %d needs an answer or pattern", index+1)
			}
			if strings.TrimSpace(pattern) != "" {
				if _, err := regexp.Compile(pattern); err != nil {
					return fmt.Errorf("question %d has an invalid pattern", index+1)
				}
			}
		default:
			return fmt.Errorf("question %d has an invalid kind", index+1)
		}
	}
	return nil
}

func publicQuizModules(raw []byte) ([]map[string]json.RawMessage, error) {
	var modules []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &modules); err != nil {
		return nil, err
	}
	for _, module := range modules {
		delete(module, "correct")
		delete(module, "answer")
		delete(module, "pattern")
		if blanks, ok := rawJSONArray(module["blanks"]); ok {
			updated := make([]json.RawMessage, len(blanks))
			copy(updated, blanks)
			for index, raw := range blanks {
				if blank, ok := rawJSONObject(raw); ok {
					delete(blank, "answers")
					if encoded, err := json.Marshal(blank); err == nil {
						updated[index] = encoded
					}
				}
			}
			if encoded, err := json.Marshal(updated); err == nil {
				module["blanks"] = encoded
			}
		}
	}
	return modules, nil
}

var blankPattern = regexp.MustCompile(`\{(\d+)\}`)

func promptBlankIDs(prompt string) []int {
	seen := map[int]bool{}
	ids := make([]int, 0, 4)
	for _, match := range blankPattern.FindAllStringSubmatch(prompt, -1) {
		id, err := strconv.Atoi(match[1])
		if err == nil && id > 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids
}

func normalizeQuizAnswer(text string, ignoreCase, ignoreWidth bool) string {
	if ignoreWidth {
		var builder strings.Builder
		for _, char := range text {
			switch {
			case char == '\u3000':
				builder.WriteRune(' ')
			case char >= '\uff01' && char <= '\uff5e':
				builder.WriteRune(char - 0xfee0)
			default:
				builder.WriteRune(char)
			}
		}
		text = builder.String()
	}
	if ignoreCase {
		text = strings.ToLower(text)
	}
	return strings.TrimSpace(text)
}

func quizBoolDefault(module map[string]json.RawMessage, key string) bool {
	value, ok := rawJSONBool(module[key])
	if !ok {
		return true
	}
	return value
}

func (s *Server) loadQuiz(ctx context.Context, id int64) (quizInfo, error) {
	var (
		q       quizInfo
		modules []byte
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT id, title, status, version, modules_json, updated_at FROM quiz WHERE id = ?`, id,
	).Scan(&q.ID, &q.Title, &q.Status, &q.Version, &modules, &q.UpdatedAt)
	q.Modules = json.RawMessage(modules)
	return q, err
}

func (s *Server) handleQuizzes(w http.ResponseWriter, r *http.Request, sess session) {
	if sess.Role == "student" {
		s.listStudentQuizzes(w, r, sess)
		return
	}
	if !requireTeacher(w, sess) {
		return
	}
	rows, err := s.db.QueryContext(r.Context(),
		`SELECT id, title, status, version, updated_at, modules_json
		   FROM quiz ORDER BY updated_at DESC, id DESC`)
	if err != nil {
		slog.Error("list quizzes", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load testing.")
		return
	}
	defer rows.Close()

	list := make([]quizListItem, 0, 8)
	for rows.Next() {
		var (
			item    quizListItem
			modules []byte
		)
		if err := rows.Scan(&item.ID, &item.Title, &item.Status, &item.Version, &item.UpdatedAt, &modules); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load testing.")
			return
		}
		var parsed []json.RawMessage
		if json.Unmarshal(modules, &parsed) == nil {
			item.ModuleCount = len(parsed)
		}
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		slog.Error("iterate quizzes", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load testing.")
		return
	}
	writeJSON(w, http.StatusOK, quizListResponse{Quizzes: list})
}

func (s *Server) handleCreateQuiz(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	var req quizRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || len([]rune(title)) > 200 {
		writeError(w, http.StatusBadRequest, "invalid_title", "Testing title must be 1 to 200 characters.")
		return
	}
	if err := validateQuizModules(req.Modules); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_modules", err.Error())
		return
	}
	stamp := now()
	result, err := s.db.ExecContext(r.Context(),
		`INSERT INTO quiz(title, status, modules_json, version, created_by, created_at, updated_at)
		 VALUES (?, 'draft', ?, 1, ?, ?, ?)`,
		title, []byte(req.Modules), sess.TeacherID, stamp, stamp,
	)
	if err != nil {
		slog.Error("create quiz", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not create testing.")
		return
	}
	id, _ := result.LastInsertId()
	writeJSON(w, http.StatusOK, quizInfo{ID: id, Title: title, Status: "draft", Version: 1, Modules: req.Modules, UpdatedAt: stamp})
}

type quizResultItem struct {
	AssignmentID int64  `json:"assignmentId"`
	Title        string `json:"title"`
	AssignedAt   string `json:"assignedAt"`
	StudentID    int64  `json:"studentId"`
	StudentName  string `json:"studentName"`
	Seat         int    `json:"seat"`
	ModuleCount  int    `json:"moduleCount"`
	Score        *int   `json:"score,omitempty"`
	SubmittedAt  string `json:"submittedAt"`
	ClassID      int64  `json:"classId"`
	ClassName    string `json:"className"`
}

func (s *Server) handleQuizResults(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_quiz", "Testing id is invalid.")
		return
	}
	rows, err := s.db.QueryContext(r.Context(),
		`SELECT qa.id, qa.title, qa.assigned_at, st.id, st.name, st.seat_no,
		        qr.score, COALESCE(qr.submitted_at, ''), qa.snapshot_json, qa.class_id, c.name
		   FROM quiz_assignment qa
		   JOIN class c ON c.id = qa.class_id
		   JOIN student st ON st.id = qa.student_id OR (qa.student_id IS NULL AND st.class_id = qa.class_id)
		   LEFT JOIN quiz_result qr ON qr.assignment_id = qa.id AND qr.student_id = st.id
		  WHERE qa.quiz_id = ?
		  ORDER BY qa.id DESC, st.seat_no`, id)
	if err != nil {
		slog.Error("list quiz results", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load results.")
		return
	}
	defer rows.Close()
	list := make([]quizResultItem, 0, 16)
	for rows.Next() {
		var (
			item     quizResultItem
			score    sql.NullInt64
			snapshot []byte
		)
		if err := rows.Scan(&item.AssignmentID, &item.Title, &item.AssignedAt, &item.StudentID,
			&item.StudentName, &item.Seat, &score, &item.SubmittedAt, &snapshot,
			&item.ClassID, &item.ClassName); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load results.")
			return
		}
		if score.Valid {
			value := int(score.Int64)
			item.Score = &value
		}
		var modules []json.RawMessage
		_ = json.Unmarshal(snapshot, &modules)
		item.ModuleCount = len(modules)
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load results.")
		return
	}
	writeJSON(w, http.StatusOK, quizResultListResponse{Results: list})
}

func (s *Server) handleQuiz(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_quiz", "Testing id is invalid.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		quiz, err := s.loadQuiz(r.Context(), id)
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "quiz_not_found", "Testing not found.")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load testing.")
			return
		}
		writeJSON(w, http.StatusOK, quiz)
	case http.MethodPut:
		s.updateQuiz(w, r, id)
	case http.MethodDelete:
		result, err := s.db.ExecContext(r.Context(), `DELETE FROM quiz WHERE id = ?`, id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete testing.")
			return
		}
		if rows, _ := result.RowsAffected(); rows == 0 {
			writeError(w, http.StatusNotFound, "quiz_not_found", "Testing not found.")
			return
		}
		writeJSON(w, http.StatusOK, okIDResponse{OK: true, ID: id})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
	}
}

func (s *Server) updateQuiz(w http.ResponseWriter, r *http.Request, id int64) {
	var req quizRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || len([]rune(title)) > 200 {
		writeError(w, http.StatusBadRequest, "invalid_title", "Testing title must be 1 to 200 characters.")
		return
	}
	if err := validateQuizModules(req.Modules); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_modules", err.Error())
		return
	}
	current, err := s.loadQuiz(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "quiz_not_found", "Testing not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save testing.")
		return
	}
	if current.Status != "draft" {
		writeError(w, http.StatusConflict, "quiz_locked", "Published testing cannot be edited. Clone to a draft.")
		return
	}
	stamp := now()
	if _, err := s.db.ExecContext(r.Context(),
		`UPDATE quiz SET title = ?, modules_json = ?, version = version + 1, updated_at = ? WHERE id = ?`,
		title, []byte(req.Modules), stamp, id,
	); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save testing.")
		return
	}
	writeJSON(w, http.StatusOK, quizInfo{ID: id, Title: title, Status: "draft", Version: current.Version + 1, Modules: req.Modules, UpdatedAt: stamp})
}

func (s *Server) handleCloneQuiz(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_quiz", "Testing id is invalid.")
		return
	}
	quiz, err := s.loadQuiz(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "quiz_not_found", "Testing not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not clone testing.")
		return
	}
	stamp := now()
	result, err := s.db.ExecContext(r.Context(),
		`INSERT INTO quiz(title, status, modules_json, version, created_by, created_at, updated_at)
		 VALUES (?, 'draft', ?, 1, ?, ?, ?)`,
		quiz.Title, []byte(quiz.Modules), sess.TeacherID, stamp, stamp,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not clone testing.")
		return
	}
	newID, _ := result.LastInsertId()
	writeJSON(w, http.StatusOK, quizInfo{ID: newID, Title: quiz.Title, Status: "draft", Version: 1, Modules: quiz.Modules, UpdatedAt: stamp})
}

func (s *Server) handlePublishQuiz(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_quiz", "Testing id is invalid.")
		return
	}
	var req publishQuizRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	quiz, err := s.loadQuiz(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "quiz_not_found", "Testing not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not publish testing.")
		return
	}
	if quiz.Status != "draft" {
		writeError(w, http.StatusConflict, "quiz_locked", "Only draft testing can be published. Clone to a draft.")
		return
	}
	state, err := s.readClassroom(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not publish testing.")
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not publish testing.")
		return
	}
	defer tx.Rollback()

	stamp := now()
	count := 0
	if len(req.StudentIDs) == 0 {
		if _, err := tx.ExecContext(r.Context(),
			`INSERT INTO quiz_assignment(quiz_id, class_id, student_id, title, snapshot_json, assigned_at, assigned_by)
			 VALUES (?, ?, NULL, ?, ?, ?, ?)`,
			quiz.ID, state.Class.ID, quiz.Title, []byte(quiz.Modules), stamp, sess.TeacherID,
		); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not publish testing.")
			return
		}
		count = 1
	} else {
		for _, studentID := range req.StudentIDs {
			var exists int64
			err := tx.QueryRowContext(r.Context(),
				`SELECT id FROM student WHERE id = ? AND class_id = ? AND status = 'active'`,
				studentID, state.Class.ID,
			).Scan(&exists)
			if errors.Is(err, sql.ErrNoRows) {
				writeError(w, http.StatusBadRequest, "student_not_found", "A target student is not in the current class.")
				return
			}
			if err != nil {
				writeError(w, http.StatusInternalServerError, "internal_error", "Could not publish testing.")
				return
			}
			if _, err := tx.ExecContext(r.Context(),
				`INSERT INTO quiz_assignment(quiz_id, class_id, student_id, title, snapshot_json, assigned_at, assigned_by)
				 VALUES (?, ?, ?, ?, ?, ?, ?)`,
				quiz.ID, state.Class.ID, studentID, quiz.Title, []byte(quiz.Modules), stamp, sess.TeacherID,
			); err != nil {
				writeError(w, http.StatusInternalServerError, "internal_error", "Could not publish testing.")
				return
			}
			count++
		}
	}
	if _, err := tx.ExecContext(r.Context(),
		`UPDATE quiz SET status = 'archived', updated_at = ? WHERE id = ?`, stamp, quiz.ID,
	); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not publish testing.")
		return
	}
	if err := tx.Commit(); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not publish testing.")
		return
	}
	s.publish(r.Context(), "quiz.assigned", quizAssignedEvent{QuizID: quiz.ID, ClassID: state.Class.ID, Count: count})
	writeJSON(w, http.StatusOK, quizAssignResponse{OK: true, Assignments: count})
}

func (s *Server) loadStudentQuizAssignment(ctx context.Context, assignmentID, studentID, classID int64) (string, []byte, error) {
	var (
		title    string
		snapshot []byte
		classOf  int64
		target   sql.NullInt64
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT class_id, student_id, title, snapshot_json FROM quiz_assignment WHERE id = ?`, assignmentID,
	).Scan(&classOf, &target, &title, &snapshot)
	if err != nil {
		return "", nil, err
	}
	if classOf != classID || (target.Valid && target.Int64 != studentID) {
		return "", nil, sql.ErrNoRows
	}
	return title, snapshot, nil
}

func (s *Server) quizResult(ctx context.Context, assignmentID, studentID int64) ([]byte, sql.NullInt64, string, error) {
	var (
		answers   []byte
		score     sql.NullInt64
		submitted sql.NullString
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT answers_json, score, submitted_at FROM quiz_result WHERE assignment_id = ? AND student_id = ?`,
		assignmentID, studentID,
	).Scan(&answers, &score, &submitted)
	if errors.Is(err, sql.ErrNoRows) {
		return []byte("{}"), sql.NullInt64{}, "", nil
	}
	return answers, score, submitted.String, err
}

func (s *Server) listStudentQuizzes(w http.ResponseWriter, r *http.Request, sess session) {
	classID := s.sessionClassID(r.Context(), sess)
	rows, err := s.db.QueryContext(r.Context(),
		`SELECT qa.id, qa.title, qa.assigned_at, qa.snapshot_json,
		        qr.score, qr.submitted_at
		   FROM quiz_assignment qa
		   LEFT JOIN quiz_result qr ON qr.assignment_id = qa.id AND qr.student_id = ?
		  WHERE qa.class_id = ? AND (qa.student_id IS NULL OR qa.student_id = ?)
		  ORDER BY qa.id DESC`,
		sess.StudentID, classID, sess.StudentID,
	)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load testing.")
		return
	}
	defer rows.Close()

	list := make([]studentQuizItem, 0, 8)
	for rows.Next() {
		var (
			id        int64
			title     string
			assigned  string
			snapshot  []byte
			score     sql.NullInt64
			submitted sql.NullString
		)
		if err := rows.Scan(&id, &title, &assigned, &snapshot, &score, &submitted); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load testing.")
			return
		}
		var modules []json.RawMessage
		_ = json.Unmarshal(snapshot, &modules)
		item := studentQuizItem{
			ID: id, Title: title, AssignedAt: assigned,
			ModuleCount: len(modules), SubmittedAt: submitted.String,
		}
		if score.Valid {
			value := score.Int64
			item.Score = &value
		}
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		slog.Error("iterate quizzes", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load testing.")
		return
	}
	writeJSON(w, http.StatusOK, studentQuizListResponse{Quizzes: list})
}

func (s *Server) handleQuizAssignment(w http.ResponseWriter, r *http.Request, sess session) {
	if sess.Role != "student" {
		writeError(w, http.StatusForbidden, "forbidden", "Student account required.")
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_quiz", "Testing id is invalid.")
		return
	}
	classID := s.sessionClassID(r.Context(), sess)
	title, snapshot, err := s.loadStudentQuizAssignment(r.Context(), id, sess.StudentID, classID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "quiz_not_found", "Testing not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load testing.")
		return
	}
	modules, err := publicQuizModules(snapshot)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load testing.")
		return
	}
	answers, score, submittedAt, err := s.quizResult(r.Context(), id, sess.StudentID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load testing.")
		return
	}
	var answerMap map[string]json.RawMessage
	_ = json.Unmarshal(answers, &answerMap)
	if answerMap == nil {
		answerMap = map[string]json.RawMessage{}
	}
	out := quizAssignmentDetail{
		ID: id, Title: title, Modules: modules,
		Answers: answerMap, SubmittedAt: submittedAt,
	}
	if score.Valid {
		value := score.Int64
		out.Score = &value
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleQuizProgress(w http.ResponseWriter, r *http.Request, sess session) {
	if sess.Role != "student" {
		writeError(w, http.StatusForbidden, "forbidden", "Student account required.")
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_quiz", "Testing id is invalid.")
		return
	}
	var req quizProgressRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.Answers) == 0 || len(req.Answers) > maxModulesJSON {
		writeError(w, http.StatusBadRequest, "invalid_answers", "Answers are invalid.")
		return
	}
	var check map[string]json.RawMessage
	if err := json.Unmarshal(req.Answers, &check); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_answers", "Answers must be a JSON object.")
		return
	}
	classID := s.sessionClassID(r.Context(), sess)
	if _, _, err := s.loadStudentQuizAssignment(r.Context(), id, sess.StudentID, classID); errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "quiz_not_found", "Testing not found.")
		return
	} else if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save answers.")
		return
	}
	_, _, submittedAt, err := s.quizResult(r.Context(), id, sess.StudentID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save answers.")
		return
	}
	if submittedAt != "" {
		writeError(w, http.StatusConflict, "quiz_submitted", "Testing is already submitted.")
		return
	}
	if _, err := s.db.ExecContext(r.Context(),
		`INSERT INTO quiz_result(assignment_id, student_id, answers_json, updated_at)
		 VALUES (?, ?, ?, ?)
		 ON CONFLICT(assignment_id, student_id) DO UPDATE SET
		   answers_json = excluded.answers_json, updated_at = excluded.updated_at
		 WHERE quiz_result.submitted_at IS NULL`,
		id, sess.StudentID, []byte(req.Answers), now(),
	); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save answers.")
		return
	}
	writeJSON(w, http.StatusOK, okResponse{OK: true})
}

func gradeQuizModule(module map[string]json.RawMessage, answer json.RawMessage) bool {
	kind, _ := rawJSONString(module["kind"])
	switch kind {
	case "choice":
		correct, _ := rawJSONFloat(module["correct"])
		given, _ := rawJSONFloat(answer)
		return given == correct
	case "multi":
		correct, _ := rawJSONArray(module["correct"])
		given, _ := rawJSONArray(answer)
		want := map[int]bool{}
		for _, value := range correct {
			if n, ok := rawJSONFloat(value); ok {
				want[int(n)] = true
			}
		}
		got := map[int]bool{}
		for _, value := range given {
			if n, ok := rawJSONFloat(value); ok {
				got[int(n)] = true
			}
		}
		if len(want) != len(got) {
			return false
		}
		for n := range want {
			if !got[n] {
				return false
			}
		}
		return true
	case "judge":
		correct, _ := rawJSONBool(module["correct"])
		given, _ := rawJSONBool(answer)
		return given == correct
	case "fill":
		if blanks, ok := rawJSONArray(module["blanks"]); ok && len(blanks) > 0 {
			given, _ := rawJSONObject(answer)
			ignoreCase := quizBoolDefault(module, "ignoreCase")
			ignoreWidth := quizBoolDefault(module, "ignoreWidth")
			for _, raw := range blanks {
				blank, _ := rawJSONObject(raw)
				idValue, _ := rawJSONFloat(blank["id"])
				text, _ := rawJSONString(given[strconv.Itoa(int(idValue))])
				if strings.TrimSpace(text) == "" {
					return false
				}
				accepted, _ := rawJSONArray(blank["answers"])
				matched := false
				for _, value := range accepted {
					want, _ := rawJSONString(value)
					if normalizeQuizAnswer(text, ignoreCase, ignoreWidth) == normalizeQuizAnswer(want, ignoreCase, ignoreWidth) {
						matched = true
						break
					}
				}
				if !matched {
					return false
				}
			}
			return true
		}
		given, _ := rawJSONString(answer)
		if pattern, _ := rawJSONString(module["pattern"]); strings.TrimSpace(pattern) != "" {
			re, err := regexp.Compile(pattern)
			return err == nil && re.MatchString(given)
		}
		want, _ := rawJSONString(module["answer"])
		return strings.EqualFold(strings.TrimSpace(given), strings.TrimSpace(want))
	}
	return false
}

func (s *Server) handleQuizSubmit(w http.ResponseWriter, r *http.Request, sess session) {
	if sess.Role != "student" {
		writeError(w, http.StatusForbidden, "forbidden", "Student account required.")
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_quiz", "Testing id is invalid.")
		return
	}
	classID := s.sessionClassID(r.Context(), sess)
	_, snapshot, err := s.loadStudentQuizAssignment(r.Context(), id, sess.StudentID, classID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "quiz_not_found", "Testing not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not submit testing.")
		return
	}
	answers, existingScore, submittedAt, err := s.quizResult(r.Context(), id, sess.StudentID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not submit testing.")
		return
	}
	if submittedAt != "" {
		out := quizAlreadySubmittedResponse{OK: true, SubmittedAt: submittedAt}
		if existingScore.Valid {
			value := existingScore.Int64
			out.Score = &value
		}
		writeJSON(w, http.StatusOK, out)
		return
	}
	var (
		modules   []map[string]json.RawMessage
		answerMap map[string]json.RawMessage
	)
	_ = json.Unmarshal(snapshot, &modules)
	_ = json.Unmarshal(answers, &answerMap)
	correct := 0
	for index, module := range modules {
		if gradeQuizModule(module, answerMap[fmt.Sprintf("%d", index)]) {
			correct++
		}
	}
	score := 0
	if len(modules) > 0 {
		score = int(float64(correct)/float64(len(modules))*100 + 0.5)
	}
	stamp := now()
	if _, err := s.db.ExecContext(r.Context(),
		`INSERT INTO quiz_result(assignment_id, student_id, answers_json, score, submitted_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(assignment_id, student_id) DO UPDATE SET
		   score = excluded.score, submitted_at = excluded.submitted_at, updated_at = excluded.updated_at`,
		id, sess.StudentID, answers, score, stamp, stamp,
	); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not submit testing.")
		return
	}
	s.publish(r.Context(), "quiz.submitted", quizSubmittedEvent{AssignmentID: id, StudentID: sess.StudentID, Score: score})
	writeJSON(w, http.StatusOK, quizSubmitResponse{
		OK: true, Score: score, Correct: correct, Total: len(modules), SubmittedAt: stamp,
	})
}

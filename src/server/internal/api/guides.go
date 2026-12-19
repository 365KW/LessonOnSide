package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
)

const maxBlocksJSON = 1 << 20

type guideInfo struct {
	ID        int64           `json:"id"`
	Title     string          `json:"title"`
	Status    string          `json:"status"`
	Version   int             `json:"version"`
	Blocks    json.RawMessage `json:"blocks,omitempty"`
	UpdatedAt string          `json:"updatedAt"`
}

type guideListItem struct {
	ID         int64  `json:"id"`
	Title      string `json:"title"`
	Status     string `json:"status"`
	Version    int    `json:"version"`
	UpdatedAt  string `json:"updatedAt"`
	BlockCount int    `json:"blockCount"`
}

type guideRequest struct {
	Title  string          `json:"title"`
	Blocks json.RawMessage `json:"blocks"`
}

type publishGuideRequest struct {
	StudentIDs []int64 `json:"studentIds"`
}

type guideAssignedEvent struct {
	GuideID int64 `json:"guideId"`
	ClassID int64 `json:"classId"`
	Count   int   `json:"count"`
}

type guideAssignResponse struct {
	OK          bool `json:"ok"`
	Assignments int  `json:"assignments"`
}

type guideSubmittedEvent struct {
	AssignmentID int64 `json:"assignmentId"`
	StudentID    int64 `json:"studentId"`
}

type guideSubmittedResponse struct {
	OK          bool   `json:"ok"`
	SubmittedAt string `json:"submittedAt"`
}

type guideAnswerResponse struct {
	Correct    bool `json:"correct"`
	BlockIndex int  `json:"blockIndex"`
	Completed  bool `json:"completed"`
}

type guideAnswerRequest struct {
	BlockIndex int             `json:"blockIndex"`
	Answer     json.RawMessage `json:"answer"`
}

type guideListResponse struct {
	Guides []guideListItem `json:"guides"`
}

type guideResultListResponse struct {
	Results []guideResultItem `json:"results"`
}

type guideAssignmentListResponse struct {
	Guides []guideAssignmentItem `json:"guides"`
}

type guideAssignmentDetail struct {
	ID          int64                        `json:"id"`
	Title       string                       `json:"title"`
	Blocks      []map[string]json.RawMessage `json:"blocks"`
	BlockIndex  int                          `json:"blockIndex"`
	Completed   bool                         `json:"completed"`
	SubmittedAt string                       `json:"submittedAt"`
}

type guideAssignmentItem struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	AssignedAt  string `json:"assignedAt"`
	BlockIndex  int    `json:"blockIndex"`
	BlockCount  int    `json:"blockCount"`
	Completed   bool   `json:"completed"`
	SubmittedAt string `json:"submittedAt"`
}

func validateGuideBlocks(raw json.RawMessage) error {
	if len(raw) == 0 || len(raw) > maxBlocksJSON {
		return errors.New("blocks are required and must be under 1 MB")
	}
	var blocks []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return errors.New("blocks must be a JSON array")
	}
	if len(blocks) == 0 || len(blocks) > 200 {
		return errors.New("guides need 1 to 200 blocks")
	}
	for index, block := range blocks {
		kind, _ := rawJSONString(block["kind"])
		switch kind {
		case "text", "html", "fill", "choice":
		default:
			return fmt.Errorf("block %d has an invalid kind", index+1)
		}
		if kind == "fill" {
			if answer, _ := rawJSONString(block["answer"]); strings.TrimSpace(answer) == "" {
				return fmt.Errorf("block %d needs an answer", index+1)
			}
		}
		if kind == "choice" {
			options, _ := rawJSONArray(block["options"])
			if len(options) < 2 {
				return fmt.Errorf("block %d needs at least two options", index+1)
			}
			correct, ok := rawJSONFloat(block["correct"])
			if !ok || correct != float64(int(correct)) || int(correct) < 0 || int(correct) >= len(options) {
				return fmt.Errorf("block %d needs a valid correct option", index+1)
			}
		}
	}
	return nil
}

func publicBlocks(raw []byte) ([]map[string]json.RawMessage, error) {
	var blocks []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return nil, err
	}
	for _, block := range blocks {
		delete(block, "answer")
		delete(block, "correct")
	}
	return blocks, nil
}

func (s *Server) loadGuide(ctx context.Context, id int64) (guideInfo, error) {
	var (
		g      guideInfo
		blocks []byte
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT id, title, status, version, blocks_json, updated_at FROM guide WHERE id = ?`, id,
	).Scan(&g.ID, &g.Title, &g.Status, &g.Version, &blocks, &g.UpdatedAt)
	g.Blocks = json.RawMessage(blocks)
	return g, err
}

func pathID(r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	return id, err == nil && id > 0
}

func (s *Server) handleGuides(w http.ResponseWriter, r *http.Request, sess session) {
	if sess.Role == "student" {
		s.listStudentGuides(w, r, sess)
		return
	}
	if !requireTeacher(w, sess) {
		return
	}
	rows, err := s.db.QueryContext(r.Context(),
		`SELECT id, title, status, version, updated_at, blocks_json
		   FROM guide ORDER BY updated_at DESC, id DESC`)
	if err != nil {
		slog.Error("list guides", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load guides.")
		return
	}
	defer rows.Close()

	list := make([]guideListItem, 0, 8)
	for rows.Next() {
		var (
			item   guideListItem
			blocks []byte
		)
		if err := rows.Scan(&item.ID, &item.Title, &item.Status, &item.Version, &item.UpdatedAt, &blocks); err != nil {
			slog.Error("scan guide", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load guides.")
			return
		}
		var parsed []json.RawMessage
		if json.Unmarshal(blocks, &parsed) == nil {
			item.BlockCount = len(parsed)
		}
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		slog.Error("iterate guides", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load guides.")
		return
	}
	writeJSON(w, http.StatusOK, guideListResponse{Guides: list})
}

func (s *Server) handleCreateGuide(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	var req guideRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || len([]rune(title)) > 200 {
		writeError(w, http.StatusBadRequest, "invalid_title", "Guide title must be 1 to 200 characters.")
		return
	}
	if err := validateGuideBlocks(req.Blocks); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_blocks", err.Error())
		return
	}
	stamp := now()
	result, err := s.db.ExecContext(r.Context(),
		`INSERT INTO guide(title, status, blocks_json, version, created_by, created_at, updated_at)
		 VALUES (?, 'draft', ?, 1, ?, ?, ?)`,
		title, []byte(req.Blocks), sess.TeacherID, stamp, stamp,
	)
	if err != nil {
		slog.Error("create guide", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not create the guide.")
		return
	}
	id, _ := result.LastInsertId()
	writeJSON(w, http.StatusOK, guideInfo{
		ID: id, Title: title, Status: "draft", Version: 1,
		Blocks: req.Blocks, UpdatedAt: stamp,
	})
}

type guideResultItem struct {
	AssignmentID int64  `json:"assignmentId"`
	Title        string `json:"title"`
	AssignedAt   string `json:"assignedAt"`
	StudentID    int64  `json:"studentId"`
	StudentName  string `json:"studentName"`
	Seat         int    `json:"seat"`
	BlockIndex   int    `json:"blockIndex"`
	BlockCount   int    `json:"blockCount"`
	Completed    bool   `json:"completed"`
	SubmittedAt  string `json:"submittedAt"`
	ClassID      int64  `json:"classId"`
	ClassName    string `json:"className"`
}

func (s *Server) handleGuideResults(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_guide", "Guide id is invalid.")
		return
	}
	rows, err := s.db.QueryContext(r.Context(),
		`SELECT ga.id, ga.title, ga.assigned_at, st.id, st.name, st.seat_no,
		        COALESCE(gp.block_index, 0), COALESCE(gp.completed, 0),
		        COALESCE(gp.submitted_at, ''), ga.snapshot_json, ga.class_id, c.name
		   FROM guide_assignment ga
		   JOIN class c ON c.id = ga.class_id
		   JOIN student st ON st.id = ga.student_id OR (ga.student_id IS NULL AND st.class_id = ga.class_id)
		   LEFT JOIN guide_progress gp ON gp.assignment_id = ga.id AND gp.student_id = st.id
		  WHERE ga.guide_id = ?
		  ORDER BY ga.id DESC, st.seat_no`, id)
	if err != nil {
		slog.Error("list guide results", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load results.")
		return
	}
	defer rows.Close()
	list := make([]guideResultItem, 0, 16)
	for rows.Next() {
		var (
			item      guideResultItem
			completed int
			snapshot  []byte
		)
		if err := rows.Scan(&item.AssignmentID, &item.Title, &item.AssignedAt, &item.StudentID,
			&item.StudentName, &item.Seat, &item.BlockIndex, &completed, &item.SubmittedAt, &snapshot,
			&item.ClassID, &item.ClassName); err != nil {
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load results.")
			return
		}
		item.Completed = completed == 1
		var blocks []json.RawMessage
		_ = json.Unmarshal(snapshot, &blocks)
		item.BlockCount = len(blocks)
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load results.")
		return
	}
	writeJSON(w, http.StatusOK, guideResultListResponse{Results: list})
}

func (s *Server) handleGuide(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_guide", "Guide id is invalid.")
		return
	}
	switch r.Method {
	case http.MethodGet:
		guide, err := s.loadGuide(r.Context(), id)
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "guide_not_found", "Guide not found.")
			return
		}
		if err != nil {
			slog.Error("load guide", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the guide.")
			return
		}
		writeJSON(w, http.StatusOK, guide)
	case http.MethodPut:
		s.updateGuide(w, r, id)
	case http.MethodDelete:
		result, err := s.db.ExecContext(r.Context(), `DELETE FROM guide WHERE id = ?`, id)
		if err != nil {
			slog.Error("delete guide", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not delete the guide.")
			return
		}
		if rows, _ := result.RowsAffected(); rows == 0 {
			writeError(w, http.StatusNotFound, "guide_not_found", "Guide not found.")
			return
		}
		writeJSON(w, http.StatusOK, okIDResponse{OK: true, ID: id})
	default:
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
	}
}

func (s *Server) updateGuide(w http.ResponseWriter, r *http.Request, id int64) {
	var req guideRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || len([]rune(title)) > 200 {
		writeError(w, http.StatusBadRequest, "invalid_title", "Guide title must be 1 to 200 characters.")
		return
	}
	if err := validateGuideBlocks(req.Blocks); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_blocks", err.Error())
		return
	}
	current, err := s.loadGuide(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "guide_not_found", "Guide not found.")
		return
	}
	if err != nil {
		slog.Error("load guide", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the guide.")
		return
	}
	if current.Status != "draft" {
		writeError(w, http.StatusConflict, "guide_locked", "Published guides cannot be edited. Clone to a draft.")
		return
	}
	stamp := now()
	if _, err := s.db.ExecContext(r.Context(),
		`UPDATE guide SET title = ?, blocks_json = ?, version = version + 1, updated_at = ? WHERE id = ?`,
		title, []byte(req.Blocks), stamp, id,
	); err != nil {
		slog.Error("update guide", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the guide.")
		return
	}
	writeJSON(w, http.StatusOK, guideInfo{
		ID: id, Title: title, Status: "draft", Version: current.Version + 1,
		Blocks: req.Blocks, UpdatedAt: stamp,
	})
}

func (s *Server) handleCloneGuide(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_guide", "Guide id is invalid.")
		return
	}
	guide, err := s.loadGuide(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "guide_not_found", "Guide not found.")
		return
	}
	if err != nil {
		slog.Error("load guide", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not clone the guide.")
		return
	}
	stamp := now()
	result, err := s.db.ExecContext(r.Context(),
		`INSERT INTO guide(title, status, blocks_json, version, created_by, created_at, updated_at)
		 VALUES (?, 'draft', ?, 1, ?, ?, ?)`,
		guide.Title, []byte(guide.Blocks), sess.TeacherID, stamp, stamp,
	)
	if err != nil {
		slog.Error("clone guide", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not clone the guide.")
		return
	}
	newID, _ := result.LastInsertId()
	writeJSON(w, http.StatusOK, guideInfo{
		ID: newID, Title: guide.Title, Status: "draft", Version: 1,
		Blocks: guide.Blocks, UpdatedAt: stamp,
	})
}

func (s *Server) handlePublishGuide(w http.ResponseWriter, r *http.Request, sess session) {
	if !requireTeacher(w, sess) {
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_guide", "Guide id is invalid.")
		return
	}
	var req publishGuideRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	guide, err := s.loadGuide(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "guide_not_found", "Guide not found.")
		return
	}
	if err != nil {
		slog.Error("load guide", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not publish the guide.")
		return
	}
	if guide.Status != "draft" {
		writeError(w, http.StatusConflict, "guide_locked", "Only draft guides can be published. Clone to a draft.")
		return
	}
	state, err := s.readClassroom(r.Context())
	if err != nil {
		slog.Error("read classroom for publish", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not publish the guide.")
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		slog.Error("publish guide tx", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not publish the guide.")
		return
	}
	defer tx.Rollback()

	stamp := now()
	count := 0
	if len(req.StudentIDs) == 0 {
		if _, err := tx.ExecContext(r.Context(),
			`INSERT INTO guide_assignment(guide_id, class_id, student_id, title, snapshot_json, assigned_at, assigned_by)
			 VALUES (?, ?, NULL, ?, ?, ?, ?)`,
			guide.ID, state.Class.ID, guide.Title, []byte(guide.Blocks), stamp, sess.TeacherID,
		); err != nil {
			slog.Error("assign guide to class", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not publish the guide.")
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
				slog.Error("check guide target", "error", err)
				writeError(w, http.StatusInternalServerError, "internal_error", "Could not publish the guide.")
				return
			}
			if _, err := tx.ExecContext(r.Context(),
				`INSERT INTO guide_assignment(guide_id, class_id, student_id, title, snapshot_json, assigned_at, assigned_by)
				 VALUES (?, ?, ?, ?, ?, ?, ?)`,
				guide.ID, state.Class.ID, studentID, guide.Title, []byte(guide.Blocks), stamp, sess.TeacherID,
			); err != nil {
				slog.Error("assign guide to student", "error", err)
				writeError(w, http.StatusInternalServerError, "internal_error", "Could not publish the guide.")
				return
			}
			count++
		}
	}
	if _, err := tx.ExecContext(r.Context(),
		`UPDATE guide SET status = 'archived', updated_at = ? WHERE id = ?`, stamp, guide.ID,
	); err != nil {
		slog.Error("archive guide", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not publish the guide.")
		return
	}
	if err := tx.Commit(); err != nil {
		slog.Error("publish guide commit", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not publish the guide.")
		return
	}

	s.publish(r.Context(), "guide.assigned", guideAssignedEvent{
		GuideID: guide.ID, ClassID: state.Class.ID, Count: count,
	})
	writeJSON(w, http.StatusOK, guideAssignResponse{OK: true, Assignments: count})
}

func (s *Server) sessionClassID(ctx context.Context, sess session) int64 {
	if sess.ClassID != 0 {
		return sess.ClassID
	}
	var id int64
	_ = s.db.QueryRowContext(ctx, `SELECT class_id FROM student WHERE id = ?`, sess.StudentID).Scan(&id)
	return id
}

func (s *Server) loadStudentAssignment(ctx context.Context, assignmentID, studentID, classID int64) (int64, string, []byte, error) {
	var (
		title    string
		snapshot []byte
		classOf  int64
		target   sql.NullInt64
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT class_id, student_id, title, snapshot_json FROM guide_assignment WHERE id = ?`, assignmentID,
	).Scan(&classOf, &target, &title, &snapshot)
	if err != nil {
		return 0, "", nil, err
	}
	if classOf != classID || (target.Valid && target.Int64 != studentID) {
		return 0, "", nil, sql.ErrNoRows
	}
	return classOf, title, snapshot, nil
}

func (s *Server) guideProgress(ctx context.Context, assignmentID, studentID int64) (int, bool, string, []byte, error) {
	var (
		blockIndex int
		completed  int
		submitted  sql.NullString
		answers    []byte
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT block_index, completed, submitted_at, answers_json
		   FROM guide_progress WHERE assignment_id = ? AND student_id = ?`,
		assignmentID, studentID,
	).Scan(&blockIndex, &completed, &submitted, &answers)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, "", []byte("{}"), nil
	}
	if err != nil {
		return 0, false, "", nil, err
	}
	return blockIndex, completed == 1, submitted.String, answers, nil
}

func (s *Server) listStudentGuides(w http.ResponseWriter, r *http.Request, sess session) {
	classID := s.sessionClassID(r.Context(), sess)
	rows, err := s.db.QueryContext(r.Context(),
		`SELECT ga.id, ga.title, ga.assigned_at, ga.snapshot_json,
		        COALESCE(gp.block_index, 0), COALESCE(gp.completed, 0), COALESCE(gp.submitted_at, '')
		   FROM guide_assignment ga
		   LEFT JOIN guide_progress gp ON gp.assignment_id = ga.id AND gp.student_id = ?
		  WHERE ga.class_id = ? AND (ga.student_id IS NULL OR ga.student_id = ?)
		  ORDER BY ga.id DESC`,
		sess.StudentID, classID, sess.StudentID,
	)
	if err != nil {
		slog.Error("list student guides", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load guides.")
		return
	}
	defer rows.Close()

	list := make([]guideAssignmentItem, 0, 8)
	for rows.Next() {
		var (
			item     guideAssignmentItem
			snapshot []byte
			done     int
		)
		if err := rows.Scan(&item.ID, &item.Title, &item.AssignedAt, &snapshot,
			&item.BlockIndex, &done, &item.SubmittedAt); err != nil {
			slog.Error("scan student guide", "error", err)
			writeError(w, http.StatusInternalServerError, "internal_error", "Could not load guides.")
			return
		}
		var blocks []json.RawMessage
		if json.Unmarshal(snapshot, &blocks) == nil {
			item.BlockCount = len(blocks)
		}
		item.Completed = done == 1
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		slog.Error("iterate guides", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load guides.")
		return
	}
	writeJSON(w, http.StatusOK, guideAssignmentListResponse{Guides: list})
}

func (s *Server) handleGuideAssignment(w http.ResponseWriter, r *http.Request, sess session) {
	if sess.Role != "student" {
		writeError(w, http.StatusForbidden, "forbidden", "Student account required.")
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_guide", "Guide id is invalid.")
		return
	}
	classID := s.sessionClassID(r.Context(), sess)
	_, title, snapshot, err := s.loadStudentAssignment(r.Context(), id, sess.StudentID, classID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "guide_not_found", "Guide not found.")
		return
	}
	if err != nil {
		slog.Error("load student guide", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the guide.")
		return
	}
	blocks, err := publicBlocks(snapshot)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the guide.")
		return
	}
	blockIndex, completed, submittedAt, _, err := s.guideProgress(r.Context(), id, sess.StudentID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not load the guide.")
		return
	}
	writeJSON(w, http.StatusOK, guideAssignmentDetail{
		ID:          id,
		Title:       title,
		Blocks:      blocks,
		BlockIndex:  blockIndex,
		Completed:   completed,
		SubmittedAt: submittedAt,
	})
}

func (s *Server) saveGuideProgress(ctx context.Context, assignmentID, studentID int64, blockIndex int, completed bool, answers []byte) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO guide_progress(assignment_id, student_id, block_index, completed, answers_json, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(assignment_id, student_id) DO UPDATE SET
		   block_index = excluded.block_index,
		   completed = excluded.completed,
		   answers_json = excluded.answers_json,
		   updated_at = excluded.updated_at
		 WHERE guide_progress.submitted_at IS NULL`,
		assignmentID, studentID, blockIndex, boolInt(completed), answers, now(),
	)
	return err
}

func (s *Server) handleGuideAnswer(w http.ResponseWriter, r *http.Request, sess session) {
	if sess.Role != "student" {
		writeError(w, http.StatusForbidden, "forbidden", "Student account required.")
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_guide", "Guide id is invalid.")
		return
	}
	var req guideAnswerRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	classID := s.sessionClassID(r.Context(), sess)
	_, _, snapshot, err := s.loadStudentAssignment(r.Context(), id, sess.StudentID, classID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "guide_not_found", "Guide not found.")
		return
	}
	if err != nil {
		slog.Error("load guide for answer", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the answer.")
		return
	}
	blockIndex, completed, _, answers, err := s.guideProgress(r.Context(), id, sess.StudentID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the answer.")
		return
	}
	if completed {
		writeError(w, http.StatusConflict, "guide_completed", "This guide is already completed.")
		return
	}
	var blocks []map[string]json.RawMessage
	if err := json.Unmarshal(snapshot, &blocks); err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the answer.")
		return
	}
	if req.BlockIndex < 0 || req.BlockIndex >= len(blocks) {
		writeError(w, http.StatusBadRequest, "invalid_block", "Block index is invalid.")
		return
	}
	if req.BlockIndex != blockIndex {
		writeError(w, http.StatusConflict, "wrong_block", "Answer the current block first.")
		return
	}

	block := blocks[blockIndex]
	kind, _ := rawJSONString(block["kind"])
	correct := false
	var stored json.RawMessage
	switch kind {
	case "text", "html":
		correct = true
	case "fill":
		var given string
		_ = json.Unmarshal(req.Answer, &given)
		if runes := []rune(given); len(runes) > 2000 {
			given = string(runes[:2000])
		}
		want, _ := rawJSONString(block["answer"])
		correct = strings.EqualFold(strings.TrimSpace(given), strings.TrimSpace(want))
		stored, _ = json.Marshal(given)
	case "choice":
		var given int
		_ = json.Unmarshal(req.Answer, &given)
		want, _ := rawJSONFloat(block["correct"])
		correct = given == int(want)
		stored, _ = json.Marshal(given)
	}

	answerMap := map[string]json.RawMessage{}
	_ = json.Unmarshal(answers, &answerMap)
	answerMap[strconv.Itoa(blockIndex)] = stored
	answers, _ = json.Marshal(answerMap)

	nextIndex := blockIndex
	if correct {
		nextIndex++
	}
	isComplete := nextIndex >= len(blocks)
	if err := s.saveGuideProgress(r.Context(), id, sess.StudentID, nextIndex, isComplete, answers); err != nil {
		slog.Error("save guide progress", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not save the answer.")
		return
	}
	writeJSON(w, http.StatusOK, guideAnswerResponse{
		Correct:    correct,
		BlockIndex: nextIndex,
		Completed:  isComplete,
	})
}

func (s *Server) handleGuideSubmit(w http.ResponseWriter, r *http.Request, sess session) {
	if sess.Role != "student" {
		writeError(w, http.StatusForbidden, "forbidden", "Student account required.")
		return
	}
	id, ok := pathID(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_guide", "Guide id is invalid.")
		return
	}
	classID := s.sessionClassID(r.Context(), sess)
	_, _, snapshot, err := s.loadStudentAssignment(r.Context(), id, sess.StudentID, classID)
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusNotFound, "guide_not_found", "Guide not found.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not submit the guide.")
		return
	}
	blockIndex, completed, submittedAt, answers, err := s.guideProgress(r.Context(), id, sess.StudentID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not submit the guide.")
		return
	}
	if submittedAt != "" {
		writeJSON(w, http.StatusOK, guideSubmittedResponse{OK: true, SubmittedAt: submittedAt})
		return
	}
	var blocks []json.RawMessage
	_ = json.Unmarshal(snapshot, &blocks)
	if !completed && blockIndex < len(blocks) {
		writeError(w, http.StatusConflict, "guide_not_finished", "Finish every block before submitting.")
		return
	}
	stamp := now()
	if _, err := s.db.ExecContext(r.Context(),
		`INSERT INTO guide_progress(assignment_id, student_id, block_index, completed, answers_json, updated_at, submitted_at)
		 VALUES (?, ?, ?, 1, ?, ?, ?)
		 ON CONFLICT(assignment_id, student_id) DO UPDATE SET
		   completed = 1, submitted_at = excluded.submitted_at, updated_at = excluded.updated_at`,
		id, sess.StudentID, blockIndex, answers, stamp, stamp,
	); err != nil {
		slog.Error("submit guide", "error", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "Could not submit the guide.")
		return
	}
	s.publish(r.Context(), "guide.submitted", guideSubmittedEvent{
		AssignmentID: id, StudentID: sess.StudentID,
	})
	writeJSON(w, http.StatusOK, guideSubmittedResponse{OK: true, SubmittedAt: stamp})
}

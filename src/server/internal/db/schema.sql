-- LessonOnSide classroom daemon schema, version 1.
-- Kept intentionally small for P0/P1: teachers, classes, machines, students,
-- classroom state, live sessions and the SSE event log.

CREATE TABLE IF NOT EXISTS schema_version (
  version INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS teacher (
  id            INTEGER PRIMARY KEY,
  username      TEXT NOT NULL UNIQUE,
  display_name  TEXT NOT NULL,
  password_hash TEXT NOT NULL,
  role          TEXT NOT NULL DEFAULT 'teacher',
  disabled      INTEGER NOT NULL DEFAULT 0,
  last_seen_at  TEXT,
  created_at    TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS class (
  id         INTEGER PRIMARY KEY,
  grade      TEXT NOT NULL DEFAULT '',
  name       TEXT NOT NULL UNIQUE,
  room       TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS machine (
  seat_no      INTEGER PRIMARY KEY,
  label        TEXT NOT NULL UNIQUE,
  ip           TEXT NOT NULL DEFAULT '',
  status       TEXT NOT NULL DEFAULT 'ready',
  last_seen_at TEXT
);

CREATE TABLE IF NOT EXISTS student (
  id            INTEGER PRIMARY KEY,
  class_id      INTEGER NOT NULL REFERENCES class(id),
  seat_no       INTEGER NOT NULL,
  student_no    TEXT NOT NULL DEFAULT '',
  name          TEXT NOT NULL,
  password_hash TEXT NOT NULL,
  points        INTEGER NOT NULL DEFAULT 0,
  status        TEXT NOT NULL DEFAULT 'active',
  last_seen_at  TEXT,
  created_at    TEXT NOT NULL,
  UNIQUE (class_id, seat_no)
);

CREATE TABLE IF NOT EXISTS classroom_state (
  id            INTEGER PRIMARY KEY CHECK (id = 1),
  class_id      INTEGER NOT NULL REFERENCES class(id),
  lesson_topic  TEXT NOT NULL DEFAULT '',
  lesson_active INTEGER NOT NULL DEFAULT 0,
  updated_at    TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS session (
  token_hash    TEXT PRIMARY KEY,
  role          TEXT NOT NULL,
  teacher_id    INTEGER REFERENCES teacher(id),
  student_id    INTEGER REFERENCES student(id),
  class_id      INTEGER REFERENCES class(id),
  seat_no       INTEGER,
  machine_label TEXT NOT NULL DEFAULT '',
  created_at    TEXT NOT NULL,
  last_seen_at  TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS ix_session_student ON session(student_id);
CREATE INDEX IF NOT EXISTS ix_session_seat    ON session(class_id, seat_no);

CREATE TABLE IF NOT EXISTS event (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  type         TEXT NOT NULL,
  payload_json TEXT NOT NULL DEFAULT '{}',
  created_at   TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS app_setting (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS access_code (
  id         INTEGER PRIMARY KEY,
  kind       TEXT NOT NULL,
  code       TEXT NOT NULL UNIQUE,
  class_id   INTEGER REFERENCES class(id),
  expires_at TEXT NOT NULL,
  created_by INTEGER REFERENCES teacher(id),
  created_at TEXT NOT NULL,
  revoked_at TEXT
);

CREATE INDEX IF NOT EXISTS ix_access_code_lookup ON access_code(code, kind);

CREATE TABLE IF NOT EXISTS machine_identity (
  seat_no                INTEGER PRIMARY KEY REFERENCES machine(seat_no),
  hostname               TEXT NOT NULL DEFAULT '',
  fingerprint            TEXT,
  fingerprint_updated_at TEXT,
  last_ip                TEXT,
  enrolled_at            TEXT
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_machine_hostname
  ON machine_identity(lower(hostname)) WHERE hostname <> '';

CREATE UNIQUE INDEX IF NOT EXISTS ux_machine_fingerprint
  ON machine_identity(fingerprint) WHERE fingerprint IS NOT NULL;

CREATE TABLE IF NOT EXISTS registration_use (
  id         INTEGER PRIMARY KEY,
  code_id    INTEGER NOT NULL REFERENCES access_code(id),
  seat_no    INTEGER NOT NULL,
  student_id INTEGER NOT NULL REFERENCES student(id),
  used_at    TEXT NOT NULL,
  UNIQUE (code_id, seat_no)
);

CREATE TABLE IF NOT EXISTS enrollment_request (
  id          INTEGER PRIMARY KEY,
  hostname    TEXT NOT NULL,
  fingerprint TEXT NOT NULL,
  ip          TEXT NOT NULL DEFAULT '',
  status      TEXT NOT NULL DEFAULT 'pending',
  seat_no     INTEGER,
  created_at  TEXT NOT NULL,
  resolved_at TEXT,
  resolved_by INTEGER REFERENCES teacher(id)
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_enrollment_pending
  ON enrollment_request(fingerprint) WHERE status = 'pending';

CREATE TABLE IF NOT EXISTS guide (
  id          INTEGER PRIMARY KEY,
  title       TEXT NOT NULL,
  status      TEXT NOT NULL DEFAULT 'draft',
  blocks_json TEXT NOT NULL DEFAULT '[]',
  version     INTEGER NOT NULL DEFAULT 1,
  created_by  INTEGER REFERENCES teacher(id),
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS guide_assignment (
  id            INTEGER PRIMARY KEY,
  guide_id      INTEGER REFERENCES guide(id) ON DELETE SET NULL,
  class_id      INTEGER NOT NULL REFERENCES class(id),
  student_id    INTEGER REFERENCES student(id),
  title         TEXT NOT NULL,
  snapshot_json TEXT NOT NULL,
  assigned_at   TEXT NOT NULL,
  assigned_by   INTEGER REFERENCES teacher(id)
);

CREATE INDEX IF NOT EXISTS ix_guide_assignment_lookup
  ON guide_assignment(class_id, student_id);

CREATE TABLE IF NOT EXISTS guide_progress (
  assignment_id INTEGER NOT NULL REFERENCES guide_assignment(id),
  student_id    INTEGER NOT NULL REFERENCES student(id),
  block_index   INTEGER NOT NULL DEFAULT 0,
  completed     INTEGER NOT NULL DEFAULT 0,
  answers_json  TEXT NOT NULL DEFAULT '{}',
  updated_at    TEXT NOT NULL,
  submitted_at  TEXT,
  PRIMARY KEY (assignment_id, student_id)
);

CREATE TABLE IF NOT EXISTS quiz (
  id           INTEGER PRIMARY KEY,
  title        TEXT NOT NULL,
  status       TEXT NOT NULL DEFAULT 'draft',
  modules_json TEXT NOT NULL DEFAULT '[]',
  version      INTEGER NOT NULL DEFAULT 1,
  created_by   INTEGER REFERENCES teacher(id),
  created_at   TEXT NOT NULL,
  updated_at   TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS quiz_assignment (
  id            INTEGER PRIMARY KEY,
  quiz_id       INTEGER REFERENCES quiz(id) ON DELETE SET NULL,
  class_id      INTEGER NOT NULL REFERENCES class(id),
  student_id    INTEGER REFERENCES student(id),
  title         TEXT NOT NULL,
  snapshot_json TEXT NOT NULL,
  assigned_at   TEXT NOT NULL,
  assigned_by   INTEGER REFERENCES teacher(id)
);

CREATE INDEX IF NOT EXISTS ix_quiz_assignment_lookup
  ON quiz_assignment(class_id, student_id);

CREATE TABLE IF NOT EXISTS quiz_result (
  assignment_id INTEGER NOT NULL REFERENCES quiz_assignment(id),
  student_id    INTEGER NOT NULL REFERENCES student(id),
  answers_json  TEXT NOT NULL DEFAULT '{}',
  score         INTEGER,
  submitted_at  TEXT,
  updated_at    TEXT NOT NULL,
  PRIMARY KEY (assignment_id, student_id)
);

CREATE TABLE IF NOT EXISTS typing_article (
  id         INTEGER PRIMARY KEY,
  title      TEXT NOT NULL,
  body       TEXT NOT NULL,
  language   TEXT NOT NULL DEFAULT 'en',
  created_by INTEGER REFERENCES teacher(id),
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS typing_session (
  id               INTEGER PRIMARY KEY,
  class_id         INTEGER NOT NULL REFERENCES class(id),
  article_id       INTEGER REFERENCES typing_article(id) ON DELETE SET NULL,
  title            TEXT NOT NULL,
  snapshot_json    TEXT NOT NULL,
  mode             TEXT NOT NULL DEFAULT 'fixed',
  duration_minutes INTEGER NOT NULL DEFAULT 10,
  allowed          INTEGER NOT NULL DEFAULT 1,
  started_at       TEXT,
  ended_at         TEXT,
  created_by       INTEGER REFERENCES teacher(id),
  created_at       TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS typing_session_config (
  session_id       INTEGER PRIMARY KEY REFERENCES typing_session(id) ON DELETE CASCADE,
  en_min           INTEGER NOT NULL DEFAULT 80,
  en_max           INTEGER NOT NULL DEFAULT 120,
  zh_min           INTEGER NOT NULL DEFAULT 10,
  zh_max           INTEGER NOT NULL DEFAULT 20,
  chars_per_line   INTEGER NOT NULL DEFAULT 80
);

CREATE TABLE IF NOT EXISTS typing_result (
  session_id   INTEGER NOT NULL REFERENCES typing_session(id),
  student_id   INTEGER NOT NULL REFERENCES student(id),
  wpm          REAL NOT NULL DEFAULT 0,
  correct      INTEGER NOT NULL DEFAULT 0,
  errors       INTEGER NOT NULL DEFAULT 0,
  elapsed_ms   INTEGER NOT NULL DEFAULT 0,
  submitted_at TEXT NOT NULL,
  PRIMARY KEY (session_id, student_id)
);

CREATE TABLE IF NOT EXISTS message (
  id              INTEGER PRIMARY KEY,
  class_id        INTEGER NOT NULL REFERENCES class(id),
  sender_role     TEXT NOT NULL,
  sender_id       INTEGER NOT NULL,
  student_id      INTEGER NOT NULL REFERENCES student(id),
  body            TEXT NOT NULL DEFAULT '',
  attachment_name TEXT NOT NULL DEFAULT '',
  attachment_data BLOB,
  read_at         TEXT,
  created_at      TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS ix_message_student ON message(student_id, id);

CREATE TABLE IF NOT EXISTS mute (
  student_id INTEGER PRIMARY KEY REFERENCES student(id),
  until      TEXT,
  reason     TEXT NOT NULL DEFAULT '',
  created_by INTEGER REFERENCES teacher(id),
  created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS quick_response (
  id               INTEGER PRIMARY KEY,
  class_id         INTEGER NOT NULL REFERENCES class(id),
  question         TEXT NOT NULL,
  options_json     TEXT NOT NULL,
  correct_index    INTEGER NOT NULL,
  duration_seconds INTEGER NOT NULL DEFAULT 20,
  status           TEXT NOT NULL DEFAULT 'live',
  started_at       TEXT NOT NULL,
  ends_at          TEXT NOT NULL,
  ended_at         TEXT,
  created_by       INTEGER REFERENCES teacher(id)
);

CREATE INDEX IF NOT EXISTS ix_quick_response_class ON quick_response(class_id, id);

CREATE TABLE IF NOT EXISTS quick_answer (
  response_id  INTEGER NOT NULL REFERENCES quick_response(id),
  student_id   INTEGER NOT NULL REFERENCES student(id),
  option_index INTEGER NOT NULL,
  correct      INTEGER,
  answered_at  TEXT NOT NULL,
  PRIMARY KEY (response_id, student_id)
);

CREATE TABLE IF NOT EXISTS homework (
  id          INTEGER PRIMARY KEY,
  class_id    INTEGER NOT NULL REFERENCES class(id),
  title       TEXT NOT NULL,
  status      TEXT NOT NULL DEFAULT 'open',
  created_by  INTEGER REFERENCES teacher(id),
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS ix_homework_class ON homework(class_id, id);

CREATE TABLE IF NOT EXISTS homework_submission (
  id           INTEGER PRIMARY KEY,
  homework_id  INTEGER REFERENCES homework(id),
  class_id     INTEGER NOT NULL REFERENCES class(id),
  student_id   INTEGER NOT NULL REFERENCES student(id),
  filename     TEXT NOT NULL,
  stored_name  TEXT NOT NULL,
  size         INTEGER NOT NULL,
  mime         TEXT NOT NULL DEFAULT '',
  submitted_at TEXT NOT NULL,
  UNIQUE (homework_id, student_id)
);

CREATE UNIQUE INDEX IF NOT EXISTS ux_homework_submission_free
  ON homework_submission(class_id, student_id) WHERE homework_id IS NULL;

CREATE INDEX IF NOT EXISTS ix_homework_submission_homework
  ON homework_submission(homework_id, student_id);

CREATE INDEX IF NOT EXISTS ix_homework_submission_class
  ON homework_submission(class_id, student_id);


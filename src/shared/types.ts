export type JsonValue = string | number | boolean | null | JsonValue[] | JsonObject;
export type JsonObject = { [key: string]: JsonValue };

export type DeviceInfo = {
  id: string;
  hostname: string;
  fingerprint: string;
  previous: string[];
  changed: boolean;
};

export type TauriBridge = {
  core?: { invoke?: (command: string, args?: Record<string, unknown>) => Promise<unknown> };
  app?: { getVersion?: () => Promise<string> };
};

declare global {
  interface Window {
    __TAURI__?: TauriBridge;
    __LOSD_BASE__?: string;
  }
}

export type EventItem = {
  id: string;
  kind: string;
  text: string;
  at: string;
};

export type ChatMessage = {
  id: number;
  from: string;
  body: string;
  attachmentName?: string;
  createdAt: string;
  read?: boolean;
};

export type SendMessageBody = {
  body: string;
  studentId?: number;
  attachmentName?: string;
  attachmentData?: string;
};

export type MessageThread = {
  studentId: number;
  studentName: string;
  last: string;
  lastAt: string;
  unread: number;
  mutedUntil?: string;
};

export type ClassInfo = {
  id: number;
  name: string;
  grade?: string;
  room?: string;
  students?: Record<string, string>;
  status?: Record<string, string>;
};

export type SeatInfo = {
  seat: number;
  machine: string;
  hostname?: string;
  fingerprint?: string;
  fingerprintUpdatedAt?: string;
  signedIn: boolean;
  studentId?: number;
  studentName?: string;
  loginTime?: string;
};

export type PresenceInfo = {
  classId: number;
  className: string;
  studentId: number;
  studentName: string;
  seat: number;
  machine: string;
  loginTime: string;
  occupiedBy: string;
};

export type EnrollmentRequestInfo = {
  id: number;
  hostname: string;
  fingerprint: string;
  ip: string;
  createdAt: string;
};

export type MachineInfo = {
  seat: number;
  machine: string;
  hostname: string;
  fingerprint: string;
  fingerprintUpdatedAt: string;
};

export type ClassroomSnapshot = {
  class: ClassInfo;
  seatCount: number;
  seatColumns: number;
  seatRows: number;
  seatLayout?: string;
  lessonTopic: string;
  updatedAt: string;
  classes?: ClassInfo[];
  seats?: SeatInfo[];
  presence?: PresenceInfo[];
  self?: SeatInfo;
  enrollmentRequests?: EnrollmentRequestInfo[];
};

export type StudentInfo = {
  id: number;
  name: string;
  seat: number;
  machine?: string;
  hostname?: string;
  points: number;
  status: string;
  lastSeenAt: string;
  createdAt: string;
  classId?: number;
  className?: string;
};

export type StudentHistoryGuide = {
  title: string;
  assignedAt: string;
  completed: boolean;
  submittedAt: string;
};

export type StudentHistoryQuiz = {
  title: string;
  assignedAt: string;
  score: number | null;
  submittedAt: string;
};

export type StudentHistoryTyping = {
  title: string;
  wpm: number;
  correct: number;
  errors: number;
  elapsedMs: number;
  submittedAt: string;
};

export type StudentHistory = {
  student: StudentInfo & { classId: number; className: string };
  session: { machine: string; loginTime: string; lastSeenAt: string } | null;
  mute: { until: string; reason: string } | null;
  guides: StudentHistoryGuide[];
  quizzes: StudentHistoryQuiz[];
  typing: StudentHistoryTyping[];
};

export type GuideBlock = {
  kind?: string;
  title?: string;
  body?: string;
  prompt?: string;
  answer?: string;
  html?: string;
  css?: string;
  js?: string;
  options?: string[];
  correct?: number;
};

export type GuideInfo = {
  id: number;
  title: string;
  status: string;
  version: number;
  blocks?: GuideBlock[];
  updatedAt: string;
  blockCount?: number;
};

export type GuideSummary = GuideInfo & { blockCount: number };

export type GuideAssignmentSummary = {
  id: number;
  title: string;
  assignedAt: string;
  blockIndex: number;
  blockCount: number;
  completed: boolean;
  submittedAt: string;
};

export type GuideAssignmentDetail = {
  id: number;
  title: string;
  blocks: GuideBlock[];
  blockIndex: number;
  blockCount?: number;
  completed: boolean;
  submittedAt: string;
};

export type GuideResultRow = {
  assignmentId: number;
  title: string;
  assignedAt: string;
  studentId: number;
  studentName: string;
  seat: number;
  blockIndex: number;
  blockCount: number;
  completed: boolean;
  submittedAt: string;
  classId: number;
  className: string;
};

export type QuizBlank = { id: number; answers: string[] };

export type QuizModule = {
  kind?: string;
  title?: string;
  body?: string;
  options?: string[];
  correct?: number | number[] | boolean;
  answer?: string;
  pattern?: string;
  blanks?: QuizBlank[];
  ignoreCase?: boolean;
  ignoreWidth?: boolean;
};

export type QuizInfo = {
  id: number;
  title: string;
  status: string;
  version: number;
  modules?: QuizModule[];
  updatedAt: string;
  moduleCount?: number;
};

export type QuizSummary = QuizInfo & { moduleCount: number };

export type QuizAssignmentSummary = {
  id: number;
  title: string;
  assignedAt: string;
  moduleCount: number;
  score?: number;
  submittedAt: string;
};

export type QuizAssignmentDetail = {
  id: number;
  title: string;
  modules: QuizModule[];
  answers: Record<string, unknown>;
  score?: number;
  submittedAt: string;
};

export type QuizResultRow = {
  assignmentId: number;
  title: string;
  assignedAt: string;
  studentId: number;
  studentName: string;
  seat: number;
  moduleCount: number;
  score?: number;
  submittedAt: string;
  classId: number;
  className: string;
};

export type TypingArticle = {
  id: number;
  title: string;
  body: string;
  language: string;
  updatedAt: string;
};

export type TypingSessionInfo = {
  id: number;
  classId: number;
  articleId: number;
  title: string;
  mode: string;
  durationMinutes: number;
  enMin: number;
  enMax: number;
  zhMin: number;
  zhMax: number;
  charsPerLine: number;
  allowed: boolean;
  startedAt: string;
  endedAt?: string;
  createdAt: string;
};

export type TypingSessionConfig = {
  articleId: number;
  mode: string;
  durationMinutes: number;
  enMin: number;
  enMax: number;
  zhMin: number;
  zhMax: number;
  charsPerLine: number;
};

export type TypingResultRow = {
  studentId: number;
  studentName: string;
  seat: number;
  submitted: boolean;
  wpm: number;
  correct: number;
  errors: number;
  elapsedMs: number;
  submittedAt: string;
};

export type TypingResultResponse = {
  ok: boolean;
  wpm: number;
  submittedAt: string;
  passed: boolean;
  standardMin: number;
  standardMax: number;
};

export type TypingCurrentResponse = {
  active: boolean;
  session?: TypingSessionInfo;
  article?: TypingArticle;
  articles?: TypingArticle[];
  result?: Omit<TypingResultRow, 'studentId' | 'studentName' | 'seat' | 'submitted'>;
};

export type QuickResponseAnswer = {
  studentId: number;
  studentName: string;
  optionIndex: number;
  correct: number;
  answeredAt: string;
};

export type QuickResponseInfo = {
  id: number;
  question: string;
  options: string[];
  durationSeconds?: number;
  status: string;
  startedAt?: string;
  endsAt: string;
  endedAt?: string;
  correctIndex?: number;
  counts?: number[];
  answers?: QuickResponseAnswer[];
  selected?: number;
  answeredAt?: string;
  result?: string;
};

export type QuickResponsePayload = { response: QuickResponseInfo | null };

export type QuickResponseHistoryResponse = { items: QuickResponseInfo[] };

export type HomeworkInfo = {
  id: number;
  classId: number;
  title: string;
  status: string;
  createdAt: string;
  updatedAt: string;
  submittedCount: number;
  studentCount: number;
};

export type HomeworkSubmissionInfo = {
  id: number;
  homeworkId?: number;
  studentId: number;
  studentName?: string;
  seat?: number;
  filename: string;
  size: number;
  mime: string;
  submittedAt: string;
};

export type StudentHomeworkItem = {
  id: number;
  classId: number;
  title: string;
  status: string;
  createdAt: string;
  updatedAt: string;
  submitted: boolean;
  submission: HomeworkSubmissionInfo | null;
  maxSizeMb?: number;
};

export type StudentHomeworkResponse = {
  homework: StudentHomeworkItem[];
  defaultMaxSizeMb: number;
};

export type TeacherHomeworkResponse = {
  homework: HomeworkInfo[];
};

export type HomeworkSubmissionRow = {
  studentId: number;
  studentName: string;
  seat: number;
  submitted: boolean;
  submissionId?: number;
  filename?: string;
  size?: number;
  mime?: string;
  submittedAt?: string;
};

export type HomeworkDetailResponse = {
  homework: HomeworkInfo;
  submissions: HomeworkSubmissionRow[];
};

export type AccessCode = {
  id: number;
  code: string;
  expiresAt: string;
};

export type TeacherUser = {
  id: number;
  username: string;
  displayName: string;
};

export type StudentUserInfo = {
  id: number;
  name: string;
  classId: number;
  className: string;
  seat: number;
  machine: string;
  loginTime: string;
};

export type TeacherLoginResponse = {
  token: string;
  role: string;
  user: TeacherUser;
  classroom?: ClassroomSnapshot;
};

export type StudentLoginResponse = {
  token: string;
  role: string;
  user: StudentUserInfo;
  classroom?: ClassroomSnapshot;
};

export type StatusResponse = {
  class: { id: number; name: string };
};

export type SettingsInfo = {
  homeworkMaxSizeMb: number;
};

export type MessageListResponse = {
  student?: { id: number; name: string };
  messages: ChatMessage[];
  mutedUntil: string;
};

export type ExportData = {
  generatedAt: string;
  classes: JsonObject[];
  students: JsonObject[];
  guides: JsonObject[];
  quizzes: JsonObject[];
};

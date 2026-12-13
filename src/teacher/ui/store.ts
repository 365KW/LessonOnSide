import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import type {
  ChatMessage,
  ClassInfo,
  ClassroomSnapshot,
  EnrollmentRequestInfo,
  GuideSummary,
  MachineInfo,
  MessageThread,
  PresenceInfo,
  QuickResponseInfo,
  QuizSummary,
  StudentInfo,
  TypingArticle,
  TypingResultRow,
  TypingSessionInfo
} from '../../shared/types';

export type QuickDraft = { question: string; options: string[]; correct: number; seconds: number };

type TeacherStore = {
  loggedIn: boolean;
  teacherName: string;
  cls: string;
  classId: number;
  seatCount: number;
  seatColumns: number;
  seatRows: number;
  seatLayout: string;
  seatHostnames: Record<number, string>;
  lessonTopic: string;
  lessonActive: boolean;
  lessonStartedAt: string;
  machines: string[];
  classes: ClassInfo[];
  presence: PresenceInfo[];
  enrollmentRequests: EnrollmentRequestInfo[];
  machineMap: MachineInfo[];
  students: StudentInfo[];
  guides: GuideSummary[];
  tests: QuizSummary[];
  typingArticles: TypingArticle[];
  typingSessions: TypingSessionInfo[];
  typingResults: TypingResultRow[];
  activeTyping: number;
  quickDraft: QuickDraft;
  quickResponse: QuickResponseInfo | null;
  messageThreads: MessageThread[];
  activeThread: number;
  chatMessages: ChatMessage[];
  chatMutedUntil: string;
  chatStudentName: string;
  setLoggedIn: (value: boolean) => void;
  setTeacherName: (name: string) => void;
  applyClassroom: (snap: ClassroomSnapshot) => void;
  setQuickDraft: (patch: Partial<QuickDraft>) => void;
  reset: () => void;
};

const DEFAULT_DRAFT: QuickDraft = { question: '', options: ['', ''], correct: 0, seconds: 20 };
const DEFAULT_MACHINES = Array.from({ length: 60 }, (_, i) => 'Machine ' + String(i + 1).padStart(2, '0'));

export const useTeacherStore = create<TeacherStore>()(
  persist(
    (set, get) => ({
      loggedIn: false,
      teacherName: '',
      cls: '',
      classId: 0,
      seatCount: 60,
      seatColumns: 10,
      seatRows: 6,
      seatLayout: '',
      seatHostnames: {},
      lessonTopic: '',
      lessonActive: false,
      lessonStartedAt: '',
      machines: DEFAULT_MACHINES,
      classes: [],
      presence: [],
      enrollmentRequests: [],
      machineMap: [],
      students: [],
      guides: [],
      tests: [],
      typingArticles: [],
      typingSessions: [],
      typingResults: [],
      activeTyping: 0,
      quickDraft: DEFAULT_DRAFT,
      quickResponse: null,
      messageThreads: [],
      activeThread: 0,
      chatMessages: [],
      chatMutedUntil: '',
      chatStudentName: '',
      setLoggedIn: (value) => set({ loggedIn: value }),
      setTeacherName: (name) => set({ teacherName: name }),
      applyClassroom: (snap) => {
        if (!snap) return;
        const seats = Array.isArray(snap.seats) ? snap.seats : [];
        set({
          cls: (snap.class && snap.class.name) || get().cls,
          classId: (snap.class && snap.class.id) || get().classId,
          seatCount: snap.seatCount || 60,
          seatColumns: snap.seatColumns || 10,
          seatRows: snap.seatRows || 6,
          seatLayout: snap.seatLayout || '',
          seatHostnames: seats.reduce<Record<number, string>>((map, seat) => {
            if (seat && Number(seat.seat) > 0 && seat.hostname) map[Number(seat.seat)] = String(seat.hostname);
            return map;
          }, {}),
          lessonTopic: snap.lessonTopic || '',
          lessonActive: Boolean(snap.lessonActive),
          lessonStartedAt: snap.lessonStartedAt || '',
          machines: seats.length ? seats.map((seat) => seat.machine) : get().machines,
          classes: Array.isArray(snap.classes) ? snap.classes : get().classes,
          enrollmentRequests: Array.isArray(snap.enrollmentRequests) ? snap.enrollmentRequests : [],
          presence: Array.isArray(snap.presence) ? snap.presence : []
        });
      },
      setQuickDraft: (patch) => set({ quickDraft: { ...get().quickDraft, ...patch } }),
      reset: () => set({
        loggedIn: false,
        teacherName: '',
        cls: '',
        classId: 0,
        seatCount: 60,
        seatColumns: 10,
        seatRows: 6,
        seatLayout: '',
        seatHostnames: {},
        lessonTopic: '',
        lessonActive: false,
        lessonStartedAt: '',
        machines: DEFAULT_MACHINES,
        classes: [],
        presence: [],
        enrollmentRequests: [],
        machineMap: [],
        students: [],
        guides: [],
        tests: [],
        typingArticles: [],
        typingSessions: [],
        typingResults: [],
        activeTyping: 0,
        quickDraft: DEFAULT_DRAFT,
        quickResponse: null,
        messageThreads: [],
        activeThread: 0,
        chatMessages: [],
        chatMutedUntil: '',
        chatStudentName: ''
      })
    }),
    {
      name: 'los-teacher-state-v1',
      partialize: (state) => ({
        teacherName: state.teacherName,
        cls: state.cls,
        classId: state.classId,
        seatCount: state.seatCount,
        seatColumns: state.seatColumns,
        seatRows: state.seatRows,
        machines: state.machines,
        quickDraft: state.quickDraft
      })
    }
  )
);

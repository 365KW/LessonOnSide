import { create } from 'zustand';
import { persist } from 'zustand/middleware';

export type QuickDraft = { question: string; options: string[]; correct: number; seconds: number };

type TeacherStore = {
  loggedIn: boolean;
  teacherName: string;
  cls: string;
  classId: number;
  seatCount: number;
  seatColumns: number;
  lessonTopic: string;
  lessonActive: boolean;
  lessonStartedAt: string;
  machines: string[];
  classes: any[];
  presence: any[];
  enrollmentRequests: any[];
  machineMap: any[];
  students: any[];
  guides: any[];
  tests: any[];
  typingArticles: any[];
  typingSessions: any[];
  typingResults: any[];
  activeTyping: number;
  quickDraft: QuickDraft;
  quickResponse: any;
  messageThreads: any[];
  activeThread: number;
  chatMessages: any[];
  chatMutedUntil: string;
  chatStudentName: string;
  setLoggedIn: (value: boolean) => void;
  setTeacherName: (name: string) => void;
  applyClassroom: (snap: any) => void;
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
          lessonTopic: snap.lessonTopic || '',
          lessonActive: Boolean(snap.lessonActive),
          lessonStartedAt: snap.lessonStartedAt || '',
          machines: seats.length ? seats.map((seat: any) => seat.machine) : get().machines,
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
        machines: state.machines,
        quickDraft: state.quickDraft
      })
    }
  )
);

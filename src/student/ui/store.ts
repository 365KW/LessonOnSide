import { create } from 'zustand';
import { persist } from 'zustand/middleware';
import type { ChatMessage, DeviceInfo, EventItem, QuizAssignmentSummary } from '../../shared/types';

export type StudentUser = { id: number; name: string; cls: string; seat: string; machine: string; loginTime: string };
export type QuickResponse = { id: number; question: string; options: string[]; selected: number | null; deadline: number; result: string; correctIndex: number };

const EMPTY_QUICK_RESPONSE: QuickResponse = { id: 0, question: '', options: [], selected: null, deadline: 0, result: '', correctIndex: -1 };
export { EMPTY_QUICK_RESPONSE };

type StudentStore = {
  loggedIn: boolean;
  avatar: string;
  user: StudentUser;
  lessonActive: boolean;
  lessonTopic: string;
  tasks: { guide: boolean; testing: boolean; typing: boolean; dm: boolean };
  events: EventItem[];
  quickResponseSeen: number[];
  quickResponse: QuickResponse;
  dmMessages: ChatMessage[];
  dmMutedUntil: string;
  dmUnread: number;
  teacherIp: string;
  device: DeviceInfo | null;
  quizAssignments: QuizAssignmentSummary[];
  setLoggedIn: (value: boolean) => void;
  patchUser: (patch: Partial<StudentUser>) => void;
  markTask: (key: 'guide' | 'testing' | 'typing' | 'dm') => void;
  pushEvent: (kind: string, text: string) => void;
  setQuickResponse: (quickResponse: QuickResponse) => void;
  setTeacherIp: (value: string) => void;
  setAvatar: (value: string) => void;
  reset: () => void;
};

const DEFAULT_USER: StudentUser = { id: 0, name: '', cls: '', seat: '', machine: '', loginTime: '' };

type PersistedStudentState = {
  avatar?: string;
  user?: Partial<StudentUser>;
  tasks?: Partial<StudentStore['tasks']>;
  events?: EventItem[];
  quickResponseSeen?: number[];
  teacherIp?: string;
};

function readPersisted(value: unknown): PersistedStudentState {
  return value && typeof value === 'object' ? value as PersistedStudentState : {};
}

export const useStudentStore = create<StudentStore>()(
  persist(
    (set, get) => ({
      loggedIn: false,
      avatar: '',
      user: DEFAULT_USER,
      lessonActive: false,
      lessonTopic: '',
      tasks: { guide: false, testing: false, typing: false, dm: false },
      events: [],
      quickResponseSeen: [],
      quickResponse: EMPTY_QUICK_RESPONSE,
      dmMessages: [],
      dmMutedUntil: '',
      dmUnread: 0,
      teacherIp: '',
      device: null,
      quizAssignments: [],
      setLoggedIn: (value) => set({ loggedIn: value }),
      patchUser: (patch) => set({ user: { ...get().user, ...patch } }),
      markTask: (key) => set({ tasks: { ...get().tasks, [key]: true } }),
      pushEvent: (kind, text) => set({
        events: get().events.concat({
          id: 'e' + Date.now() + Math.random().toString(16).slice(2, 6),
          kind, text, at: new Date().toISOString()
        }).slice(-100)
      }),
      setQuickResponse: (quickResponse) => set({ quickResponse }),
      setTeacherIp: (value) => set({ teacherIp: value }),
      setAvatar: (value) => set({ avatar: value }),
      reset: () => set({
        loggedIn: false,
        avatar: '',
        user: DEFAULT_USER,
        lessonActive: false,
        lessonTopic: '',
        tasks: { guide: false, testing: false, typing: false, dm: false },
        events: [],
        quickResponseSeen: [],
        quickResponse: EMPTY_QUICK_RESPONSE,
        dmMessages: [],
        dmMutedUntil: '',
        dmUnread: 0,
        quizAssignments: []
      })
    }),
    {
      name: 'los-student-state-v1',
      partialize: (state) => ({
        avatar: state.avatar,
        user: state.user,
        tasks: state.tasks,
        events: state.events,
        quickResponseSeen: state.quickResponseSeen,
        teacherIp: state.teacherIp
      }),
      merge: (persisted, current) => {
        const saved = readPersisted(persisted);
        return {
          ...current,
          avatar: saved.avatar ?? current.avatar,
          user: { ...current.user, ...(saved.user || {}) },
          tasks: { ...current.tasks, ...(saved.tasks || {}) },
          events: Array.isArray(saved.events) ? saved.events : current.events,
          quickResponseSeen: Array.isArray(saved.quickResponseSeen) ? saved.quickResponseSeen : current.quickResponseSeen,
          teacherIp: saved.teacherIp ?? current.teacherIp
        };
      }
    }
  )
);

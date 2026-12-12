import { create } from 'zustand';
import { persist } from 'zustand/middleware';

export type StudentUser = { id: number; name: string; cls: string; seat: string; machine: string; loginTime: string };
export type Buzz = { id: number; question: string; options: string[]; selected: number | null; deadline: number; result: string; correctIndex: number };

const EMPTY_BUZZ: Buzz = { id: 0, question: '', options: [], selected: null, deadline: 0, result: '', correctIndex: -1 };
export { EMPTY_BUZZ };

type StudentStore = {
  loggedIn: boolean;
  avatar: string;
  user: StudentUser;
  lessonActive: boolean;
  lessonTopic: string;
  tasks: { guide: boolean; testing: boolean; typing: boolean; dm: boolean };
  events: any[];
  buzzSeen: number[];
  buzz: Buzz;
  dmMessages: any[];
  dmMutedUntil: string;
  dmUnread: number;
  teacherIp: string;
  proxy: { enabled: boolean; address: string };
  instructions: string;
  device: any;
  quizAssignments: any[];
  setLoggedIn: (value: boolean) => void;
  patchUser: (patch: Partial<StudentUser>) => void;
  markTask: (key: 'guide' | 'testing' | 'typing' | 'dm') => void;
  pushEvent: (kind: string, text: string) => void;
  setBuzz: (buzz: Buzz) => void;
  setTeacherIp: (value: string) => void;
  setProxy: (patch: Partial<{ enabled: boolean; address: string }>) => void;
  setAvatar: (value: string) => void;
  reset: () => void;
};

const DEFAULT_USER: StudentUser = { id: 0, name: '', cls: '', seat: '', machine: '', loginTime: '' };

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
      buzzSeen: [],
      buzz: EMPTY_BUZZ,
      dmMessages: [],
      dmMutedUntil: '',
      dmUnread: 0,
      teacherIp: '',
      proxy: { enabled: false, address: '' },
      instructions: '',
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
      setBuzz: (buzz) => set({ buzz }),
      setTeacherIp: (value) => set({ teacherIp: value }),
      setProxy: (patch) => set({ proxy: { ...get().proxy, ...patch } }),
      setAvatar: (value) => set({ avatar: value }),
      reset: () => set({
        loggedIn: false,
        lessonActive: false,
        lessonTopic: '',
        buzz: EMPTY_BUZZ,
        dmMessages: [],
        dmMutedUntil: '',
        user: { ...get().user, machine: '', loginTime: '' }
      })
    }),
    {
      name: 'los-student-state-v1',
      partialize: (state) => ({
        avatar: state.avatar,
        user: state.user,
        tasks: state.tasks,
        events: state.events,
        buzzSeen: state.buzzSeen,
        teacherIp: state.teacherIp,
        proxy: state.proxy,
        instructions: state.instructions
      }),
      merge: (persisted: any, current) => {
        const saved = persisted || {};
        return {
          ...current,
          ...saved,
          user: { ...current.user, ...(saved.user || {}) },
          tasks: { ...current.tasks, ...(saved.tasks || {}) },
          proxy: { ...current.proxy, ...(saved.proxy || {}) }
        };
      }
    }
  )
);

import { useEffect, useState } from 'react';
import { API } from './api';
import { loadClassroom } from './classroom';
import { useStudentStore } from './store';

export function useStudentEvents(enabled: boolean) {
  useEffect(() => {
    if (!enabled || !API.token) return;
    let timer: number | undefined;
    const pending = new Set<string>();
    const schedule = (type: string) => {
      pending.add(type);
      window.clearTimeout(timer);
      timer = window.setTimeout(async () => {
        const types = [...pending];
        pending.clear();
        try {
          await loadClassroom();
          types.forEach((item) => window.dispatchEvent(new CustomEvent('los:refresh', { detail: item })));
        } catch (_) {}
      }, 200);
    };
    const source = new EventSource(`${API.base()}/api/events?token=${encodeURIComponent(API.token)}`);
    ['classroom.updated', 'lesson.started', 'lesson.ended'].forEach((type) => source.addEventListener(type, () => schedule(type)));
    ['quick-response.started', 'quick-response.ended'].forEach((type) => source.addEventListener(type, () => schedule(type)));
    ['typing.started', 'typing.updated', 'typing.ended', 'guide.assigned', 'quiz.assigned', 'message.new', 'homework.updated'].forEach((type) => source.addEventListener(type, () => schedule(type)));
    source.addEventListener('student.updated', (event) => {
      try {
        const packet = JSON.parse((event as MessageEvent).data);
        const payload = packet.data || {};
        if (Number(payload.studentId) === Number(useStudentStore.getState().user.id)) window.dispatchEvent(new CustomEvent('los:refresh', { detail: 'student.updated' }));
      } catch (_) {}
    });
    return () => {
      source.close();
      window.clearTimeout(timer);
    };
  }, [enabled]);
}

export function useLosRefresh(handler: (type: string) => void) {
  useEffect(() => {
    const listener = (event: Event) => handler(String((event as CustomEvent).detail || ''));
    window.addEventListener('los:refresh', listener);
    return () => window.removeEventListener('los:refresh', listener);
  }, [handler]);
}

export function useQuickResponseTicker(active: boolean) {
  const [, setTick] = useState(0);
  useEffect(() => {
    if (!active) return;
    const timer = window.setInterval(() => setTick((value) => value + 1), 500);
    return () => window.clearInterval(timer);
  }, [active]);
}

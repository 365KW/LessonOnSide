import { useEffect, useState } from 'react';
import { API } from './api';
import { useTeacherStore } from './store';

export function useTeacherEvents(enabled: boolean) {
  const [connected, setConnected] = useState(false);
  const applyClassroom = useTeacherStore((s) => s.applyClassroom);

  useEffect(() => {
    if (!enabled || !API.token) return;
    let timer: number | undefined;
    const pending = new Set<string>();
    const schedule = (type: string) => {
      pending.add(type);
      clearTimeout(timer);
      timer = window.setTimeout(async () => {
        const types = [...pending];
        pending.clear();
        try {
          applyClassroom(await API.classroom());
          types.forEach((item) => window.dispatchEvent(new CustomEvent('los:refresh', { detail: item })));
        } catch (_) {}
      }, 200);
    };
    const source = new EventSource(`${API.base()}/api/events?token=${encodeURIComponent(API.token)}`);
    source.onopen = () => setConnected(true);
    source.onerror = () => setConnected(false);
    [
      'classroom.updated', 'lesson.started', 'lesson.ended', 'student.online', 'student.offline',
      'student.updated', 'machine.updated', 'enrollment.requested', 'enrollment.resolved',
      'message.new', 'mute.updated', 'quick-response.started', 'quick-response.answered', 'quick-response.ended',
      'typing.started', 'typing.updated', 'typing.ended', 'typing.result',
      'guide.submitted', 'quiz.submitted', 'student.removed', 'homework.updated'
    ].forEach((type) => source.addEventListener(type, () => schedule(type)));
    return () => {
      source.close();
      clearTimeout(timer);
      setConnected(false);
    };
  }, [enabled, applyClassroom]);

  return connected;
}

export function useLosRefresh(handler: (type: string) => void) {
  useEffect(() => {
    const listener = (event: Event) => handler(String((event as CustomEvent).detail || ''));
    window.addEventListener('los:refresh', listener);
    return () => window.removeEventListener('los:refresh', listener);
  }, [handler]);
}

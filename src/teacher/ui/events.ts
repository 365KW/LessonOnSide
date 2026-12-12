import { useEffect, useState } from 'react';
import { API } from './api';
import { useTeacherStore } from './store';

export function useTeacherEvents(enabled: boolean) {
  const [connected, setConnected] = useState(false);
  const applyClassroom = useTeacherStore((s) => s.applyClassroom);

  useEffect(() => {
    if (!enabled || !API.token) return;
    let timer: number | undefined;
    const schedule = (type: string) => {
      clearTimeout(timer);
      timer = window.setTimeout(async () => {
        try {
          applyClassroom(await API.classroom());
          window.dispatchEvent(new CustomEvent('los:refresh', { detail: type }));
        } catch (err: any) {
          if (err && err.status === 401) window.dispatchEvent(new Event('los:session-expired'));
        }
      }, 200);
    };
    const source = new EventSource(`${API.base()}/api/events?since=0&token=${encodeURIComponent(API.token)}`);
    source.onopen = () => setConnected(true);
    source.onerror = () => setConnected(false);
    [
      'classroom.updated', 'lesson.started', 'lesson.ended', 'student.online', 'student.offline',
      'student.updated', 'machine.updated', 'enrollment.requested', 'enrollment.resolved',
      'message.new', 'mute.updated', 'quick-response.started', 'quick-response.answered', 'quick-response.ended'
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

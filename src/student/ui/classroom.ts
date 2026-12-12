import { API } from './api';
import { useStudentStore } from './store';

export async function loadClassroom() {
  const snap = await API.classroom();
  const store = useStudentStore.getState();
  const wasActive = store.lessonActive;
  if (snap.class && snap.class.name) store.patchUser({ cls: snap.class.name });
  useStudentStore.setState({ lessonActive: Boolean(snap.lessonActive), lessonTopic: snap.lessonTopic || '' });
  if (snap.self) {
    store.patchUser({
      seat: String(snap.self.seat || ''),
      machine: snap.self.machine || '',
      loginTime: snap.self.loginTime || store.user.loginTime || ''
    });
  }
  if (store.loggedIn && wasActive !== Boolean(snap.lessonActive)) {
    store.pushEvent('class', snap.lessonActive ? 'Lesson started.' : 'Lesson ended.');
  }
  return snap;
}

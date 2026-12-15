import { API } from './api';
import { useStudentStore } from './store';

export async function loadClassroom() {
  const snap = await API.classroom();
  const store = useStudentStore.getState();
  if (snap.class && snap.class.name) store.patchUser({ cls: snap.class.name });
  useStudentStore.setState({ lessonTopic: snap.lessonTopic || '' });
  if (snap.self) {
    store.patchUser({
      seat: String(snap.self.seat || ''),
      machine: snap.self.machine || '',
      loginTime: snap.self.loginTime || store.user.loginTime || ''
    });
  }
  return snap;
}

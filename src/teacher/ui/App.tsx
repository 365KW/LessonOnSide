import { Spin } from 'antd';
import { useEffect, useState, type ReactNode } from 'react';
import { Navigate, Route, Routes, useNavigate } from 'react-router-dom';
import { API } from './api';
import AppLayout from './components/AppLayout';
import ClassroomPage from './pages/ClassroomPage';
import GuidesPage from './pages/GuidesPage';
import HomeworkPage from './pages/HomeworkPage';
import QuickResponsePage from './pages/QuickResponsePage';
import LoginPage from './pages/LoginPage';
import ManagementPage from './pages/ManagementPage';
import MessagesPage from './pages/MessagesPage';
import TestingPage from './pages/TestingPage';
import TypingPage from './pages/TypingPage';
import { useTeacherStore } from './store';

function RequireAuth({ children }: { children: ReactNode }) {
  const loggedIn = useTeacherStore((s) => s.loggedIn);
  if (!loggedIn) return <Navigate to="/login" replace />;
  return <>{children}</>;
}

export default function App() {
  const navigate = useNavigate();
  const loggedIn = useTeacherStore((s) => s.loggedIn);
  const setLoggedIn = useTeacherStore((s) => s.setLoggedIn);
  const setTeacherName = useTeacherStore((s) => s.setTeacherName);
  const applyClassroom = useTeacherStore((s) => s.applyClassroom);
  const reset = useTeacherStore((s) => s.reset);
  const [booting, setBooting] = useState(true);

  useEffect(() => {
    API.restore();
    if (!API.token) {
      setBooting(false);
      return;
    }
    API.me()
      .then(async (data) => {
        setTeacherName((data.user && data.user.displayName) || 'Teacher');
        setLoggedIn(true);
        applyClassroom(await API.classroom());
      })
      .catch(() => {
        API.clear();
        reset();
      })
      .finally(() => setBooting(false));
  }, [applyClassroom, setLoggedIn, setTeacherName]);

  useEffect(() => {
    const expired = () => {
      API.clear();
      reset();
      navigate('/login', { replace: true });
    };
    window.addEventListener('los:session-expired', expired);
    return () => window.removeEventListener('los:session-expired', expired);
  }, [navigate, reset]);

  if (booting) {
    return (
      <div className="boot-screen">
        <Spin size="large" />
      </div>
    );
  }

  return (
    <Routes>
      <Route path="/login" element={loggedIn ? <Navigate to="/classroom" replace /> : <LoginPage />} />
      <Route
        element={
          <RequireAuth>
            <AppLayout />
          </RequireAuth>
        }
      >
        <Route path="/" element={<Navigate to="/classroom" replace />} />
        <Route path="/classroom" element={<ClassroomPage />} />
        <Route path="/manage" element={<ManagementPage />} />
        <Route path="/guides" element={<GuidesPage />} />
        <Route path="/testing" element={<TestingPage />} />
        <Route path="/typing" element={<TypingPage />} />
        <Route path="/quick-response" element={<QuickResponsePage />} />
        <Route path="/homework" element={<HomeworkPage />} />
        <Route path="/messages" element={<MessagesPage />} />
      </Route>
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  );
}

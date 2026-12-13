import { Spin } from 'antd';
import { lazy, Suspense, useEffect, useState, type ReactNode } from 'react';
import { Navigate, Route, Routes, useNavigate } from 'react-router-dom';
import { API } from './api';
import AppLayout from './components/AppLayout';
import LoginPage from './pages/LoginPage';
import { useTeacherStore } from './store';

const ClassroomPage = lazy(() => import('./pages/ClassroomPage'));
const GuidesPage = lazy(() => import('./pages/GuidesPage'));
const HomeworkPage = lazy(() => import('./pages/HomeworkPage'));
const QuickResponsePage = lazy(() => import('./pages/QuickResponsePage'));
const ManagementPage = lazy(() => import('./pages/ManagementPage'));
const MessagesPage = lazy(() => import('./pages/MessagesPage'));
const TestingPage = lazy(() => import('./pages/TestingPage'));
const TypingPage = lazy(() => import('./pages/TypingPage'));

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
    <Suspense fallback={<div className="boot-screen"><Spin size="large" /></div>}>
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
    </Suspense>
  );
}

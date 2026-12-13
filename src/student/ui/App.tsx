import { Spin } from 'antd';
import { lazy, Suspense, useEffect, useState, type ReactNode } from 'react';
import { Navigate, Route, Routes, useNavigate } from 'react-router-dom';
import { API, setSessionBase } from './api';
import { loadClassroom } from './classroom';
import StudentLayout from './components/StudentLayout';
import LoginPage from './pages/LoginPage';
import { useStudentStore } from './store';

const DmPage = lazy(() => import('./pages/DmPage'));
const GuidePage = lazy(() => import('./pages/GuidePage'));
const HomeworkPage = lazy(() => import('./pages/HomeworkPage'));
const HomePage = lazy(() => import('./pages/HomePage'));
const ProfilePage = lazy(() => import('./pages/ProfilePage'));
const TestingPage = lazy(() => import('./pages/TestingPage'));
const TypingPage = lazy(() => import('./pages/TypingPage'));

function RequireAuth({ children }: { children: ReactNode }) {
  const loggedIn = useStudentStore((s) => s.loggedIn);
  if (!loggedIn) return <Navigate to="/login" replace />;
  return <>{children}</>;
}

export default function App() {
  const navigate = useNavigate();
  const loggedIn = useStudentStore((s) => s.loggedIn);
  const setLoggedIn = useStudentStore((s) => s.setLoggedIn);
  const patchUser = useStudentStore((s) => s.patchUser);
  const reset = useStudentStore((s) => s.reset);
  const [booting, setBooting] = useState(true);

  useEffect(() => {
    API.restore();
    if (!API.token) {
      setBooting(false);
      return;
    }
    API.me()
      .then(async (data) => {
        const user = data.user || {};
        patchUser({
          id: Number(user.id || 0),
          name: user.name || '',
          cls: user.className || '',
          seat: user.seat == null ? '' : String(user.seat),
          machine: user.machine || ''
        });
        setSessionBase(API.base());
        setLoggedIn(true);
        await loadClassroom().catch(() => {});
      })
      .catch(() => {
        API.clear();
        setSessionBase('');
        reset();
      })
      .finally(() => setBooting(false));
  }, [patchUser, setLoggedIn]);

  useEffect(() => {
    const expired = () => {
      API.clear();
      setSessionBase('');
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
        <Route path="/login" element={loggedIn ? <Navigate to="/home" replace /> : <LoginPage />} />
        <Route
          element={
            <RequireAuth>
              <StudentLayout />
            </RequireAuth>
          }
        >
          <Route path="/" element={<Navigate to="/home" replace />} />
          <Route path="/home" element={<HomePage />} />
          <Route path="/profile" element={<ProfilePage />} />
          <Route path="/guide" element={<GuidePage />} />
          <Route path="/testing" element={<TestingPage />} />
          <Route path="/typing" element={<TypingPage />} />
          <Route path="/homework" element={<HomeworkPage />} />
          <Route path="/dm" element={<DmPage />} />
        </Route>
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </Suspense>
  );
}

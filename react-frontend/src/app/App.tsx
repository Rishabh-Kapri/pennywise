import { Provider } from 'react-redux';
import { store } from './store';
import { BrowserRouter, Navigate, Route, Routes, useParams } from 'react-router-dom';
import { lazy, Suspense } from 'react';
import { ProtectedRoute } from '@/features/auth/components/ProtectedRoute';
import { AppLoader } from '@/components/common/AppLoader/AppLoader';
import { useAppSelector } from './hooks';
import { selectIsAuthenticated } from '@/features/auth/store/authSlice';
import { pages } from './pages';

const Layout = lazy(pages.layout);
const Login = lazy(() => pages.login().then((module) => ({ default: module.Login })));
const Homepage = lazy(pages.home);
const LegalPage = lazy(() => import('@/features/home/components/LegalPage'));
const Dashboard = lazy(pages.dashboard);
const Budget = lazy(pages.budget);
const BudgetOnboarding = lazy(
  () => import('@/features/budget/components/BudgetOnboarding'),
);
const Settings = lazy(pages.settings);
const Accounts = lazy(pages.accounts);
const Transaction = lazy(() => pages.transactions().then((module) => ({ default: module.Transaction })));
const Payees = lazy(pages.payees);
const Reports = lazy(pages.reports);

/** /loans/:id kept working after loans moved into Settings. */
function LoansRedirect() {
  const { id } = useParams<{ id: string }>();
  const target = id ? `/settings?section=loans&account=${id}` : '/settings?section=loans';
  return <Navigate to={target} replace />;
}

/** The landing page for visitors; someone already signed in goes to the app. */
function HomeRoute() {
  const isAuthenticated = useAppSelector(selectIsAuthenticated);
  if (isAuthenticated) return <Navigate to="/dashboard" replace />;
  return <Homepage />;
}

function App() {
  return (
    <Provider store={store}>
      <BrowserRouter>
        <Routes>
          <Route path="/" element={<HomeRoute />} />
          <Route path="/terms" element={<LegalPage />} />
          <Route path="/privacy" element={<LegalPage />} />

          <Route path="/login" element={<Login />} />
          <Route path="/signup" element={<Login />} />

          <Route
            path="/budget/new"
            element={
              <ProtectedRoute>
                <Suspense fallback={<AppLoader fullScreen />}>
                  <BudgetOnboarding />
                </Suspense>
              </ProtectedRoute>
            }
          />

          {/* Protected routes - require authentication */}
          <Route
            element={
              <ProtectedRoute>
                <Layout />
              </ProtectedRoute>
            }>
            <Route path="/dashboard" element={<Dashboard />} />
            <Route path="/budget" element={<Budget />} />
            <Route path="/settings" element={<Settings />} />
            <Route path="/transactions/:id?" element={<Transaction />} />
            <Route path="/accounts" element={<Accounts />} />
            <Route path="/loans/:id?" element={<LoansRedirect />} />
            <Route path="/payees" element={<Payees />} />
            <Route path="/reports" element={<Reports />} />
            {/* These all live in Settings now; keep the old paths working */}
            <Route path="/activity" element={<Navigate to="/settings?section=jobs" replace />} />
            <Route
              path="/recurring"
              element={<Navigate to="/settings?section=recurring" replace />}
            />
            <Route path="/review" element={<Navigate to="/settings?section=review" replace />} />
          </Route>
        </Routes>
      </BrowserRouter>
    </Provider>
  );
}

export default App;

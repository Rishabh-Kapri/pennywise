import { Provider } from 'react-redux';
import { store } from './store';
import { BrowserRouter, Navigate, Route, Routes, useParams } from 'react-router-dom';
import { lazy, Suspense } from 'react';
import { ProtectedRoute } from '@/features/auth/components/ProtectedRoute';
import { AppLoader } from '@/components/common/AppLoader/AppLoader';
import { useAppSelector } from './hooks';
import { selectIsAuthenticated } from '@/features/auth/store/authSlice';
import { lazyPage } from './pages';

const Layout = lazyPage('layout');
const Login = lazyPage('login');
const Homepage = lazyPage('home');
const FeaturePage = lazyPage('features');
const LegalPage = lazy(() => import('@/features/home/components/LegalPage'));
const Dashboard = lazyPage('dashboard');
const Budget = lazyPage('budget');
const BudgetOnboarding = lazy(
  () => import('@/features/budget/components/BudgetOnboarding'),
);
const Settings = lazyPage('settings');
const Accounts = lazyPage('accounts');
const Transaction = lazyPage('transactions');
const Payees = lazyPage('payees');
const Reports = lazyPage('reports');
const Plan = lazyPage('plan');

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
          <Route path="/features/:id" element={<FeaturePage />} />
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
            <Route path="/plan" element={<Plan />} />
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

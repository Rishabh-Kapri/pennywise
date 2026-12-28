import { Outlet, useLocation } from 'react-router-dom';
import { Fragment, lazy, Suspense, useContext, useEffect, useState, type ComponentType, type ReactNode } from 'react';
import { Navbar } from '../Navbar/Navbar';
import { SidePanelContentContext, SidePanelSetterContext } from '../slots';
import styles from './Layout.module.css';
import { selectAllBudgets, selectSelectedBudget } from '@/features/budget/store/budgetSlice';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { preloadDailyPages } from '@/app/pages';
import { loadBudgets } from '@/app/startup';
import { WebSocketProvider } from '@/features/websocket/WebSocketProvider';
import { selectIsDemoUser } from '@/features/auth/store/authSlice';
import { selectOnboarding } from '@/features/onboarding/hooks/useOnboarding';
import { useCanEdit } from '@/features/sharing/useCanEdit';
import { setQuestion, useQuestion } from '@/features/memory/paymentQuestion';
import { isOwner } from '@/features/sharing/types';
import { AppLoader } from '@/components/common/AppLoader/AppLoader';

// The chat is an extra: if its chunk can't be fetched the rest of the app still works.
const AgentChat = lazy<ComponentType>(() =>
  import('@/features/agent/components/AgentChat')
    .then((module) => ({ default: module.AgentChat }))
    .catch(() => ({ default: () => null })),
);
const BudgetOnboarding = lazy(() => import('@/features/budget/components/BudgetOnboarding'));
const OnboardingWizard = lazy(() => import('@/features/onboarding/components/OnboardingWizard'));

const PaymentQuestionCard = lazy<ComponentType>(() =>
  import('@/features/memory/PaymentQuestionCard').catch(() => ({ default: () => null })),
);

function PaymentQuestion() {
  const canEdit = useCanEdit();
  // The question lives outside React. Drop it with the budget visit.
  useEffect(() => () => setQuestion(null), []);
  if (!useQuestion() || !canEdit) return null;
  return (
    <Suspense fallback={null}>
      <PaymentQuestionCard />
    </Suspense>
  );
}

function SidePanelProvider({ children }: { children: ReactNode }) {
  const [content, setContent] = useState<ReactNode>(null);
  return (
    <SidePanelSetterContext.Provider value={setContent}>
      <SidePanelContentContext.Provider value={content}>{children}</SidePanelContentContext.Provider>
    </SidePanelSetterContext.Provider>
  );
}

function MainWithSidePanel() {
  const sidePanelContent = useContext(SidePanelContentContext);
  const isDashboard = useLocation().pathname === '/dashboard';

  return (
    <div className={styles.mainWrapper}>
      <main className={`${styles.mainContent} ${isDashboard ? styles.dashboardMainContent : ''}`}>
        <Suspense fallback={<AppLoader />}>
          <Outlet />
        </Suspense>
      </main>
      {sidePanelContent && <aside className={styles.sidePanel}>{sidePanelContent}</aside>}
      <Suspense fallback={null}>
        <AgentChat />
      </Suspense>
    </div>
  );
}

export default function Layout() {
  const dispatch = useAppDispatch();
  const budgets = useAppSelector(selectAllBudgets);
  const onboarding = useAppSelector(selectOnboarding);
  const isDemoUser = useAppSelector(selectIsDemoUser);
  const visit = useAppSelector((state) => state.budgets.visit);
  const selectedRole = useAppSelector(selectSelectedBudget)?.role;
  const [hasLoadedBudgets, setHasLoadedBudgets] = useState(false);

  useEffect(() => {
    loadBudgets(dispatch).finally(() => setHasLoadedBudgets(true));
    preloadDailyPages();
  }, [dispatch]);

  // The first load decides what to show (the app, setup or a new budget), so
  // wait for it instead of drawing an empty app.
  if (!hasLoadedBudgets && budgets.length === 0) {
    return <AppLoader fullScreen label="Opening your budget" />;
  }

  if (hasLoadedBudgets && budgets.length === 0) {
    return (
      <Suspense fallback={<AppLoader fullScreen />}>
        <BudgetOnboarding />
      </Suspense>
    );
  }

  // A budget that hasn't finished setup opens the wizard instead of the app.
  // The websocket stays up so imported transactions arrive while it runs.
  // Only the owner runs setup: it writes AI keys and mailboxes, which a
  // member can't change. Someone who joined an unfinished budget gets the app.
  if (hasLoadedBudgets && onboarding && onboarding.step !== 'done' && !isDemoUser && isOwner(selectedRole)) {
    return (
      <Fragment key={visit}>
        <WebSocketProvider />
        <Suspense fallback={<AppLoader fullScreen />}>
          <OnboardingWizard />
        </Suspense>
      </Fragment>
    );
  }

  // Drop local editors, panels, socket subscriptions and page requests together.
  return (
    <div className={styles.layout} key={visit}>
      <WebSocketProvider />
      <Navbar />
      {/* Empty, but its gap is part of the space above the page. */}
      <header />
      <SidePanelProvider>
        <MainWithSidePanel />
        <PaymentQuestion />
      </SidePanelProvider>
    </div>
  );
}

import { Outlet, useLocation } from 'react-router-dom';
import { lazy, Suspense, useContext, useEffect, useMemo, useState, type ComponentType, type ReactNode } from 'react';
import { Navbar } from '../Navbar/Navbar';
import { LayoutSlotContentContext, LayoutSlotSettersContext } from '../slots';
import styles from './Layout.module.css';
import { selectAllBudgets, selectSelectedBudget } from '@/features/budget/store/budgetSlice';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { preloadDailyPages } from '@/app/pages';
import { loadBudgets } from '@/app/startup';
import { WebSocketProvider } from '@/features/websocket/WebSocketProvider';
import { selectIsDemoUser } from '@/features/auth/store/authSlice';
import { selectOnboarding } from '@/features/onboarding/hooks/useOnboarding';
import { useQuestion } from '@/features/memory/paymentQuestion';
import { isOwner } from '@/features/sharing/types';
import { AppLoader } from '@/components/common/AppLoader/AppLoader';

// The chat is an extra: if its chunk can't be fetched the rest of the app still works.
const AgentChat = lazy<ComponentType>(() =>
  import('@/features/agent/components/AgentChat')
    .then((module) => ({ default: module.AgentChat }))
    .catch(() => ({ default: () => null })),
);
const PaymentQuestionCard = lazy<ComponentType>(() => import('@/features/memory/PaymentQuestionCard').catch(() => ({ default: () => null })));
const BudgetOnboarding = lazy(() => import('@/features/budget/components/BudgetOnboarding'));
const OnboardingWizard = lazy(() => import('@/features/onboarding/components/OnboardingWizard'));

function LayoutSlotsProvider({ children }: { children: ReactNode }) {
  const [headerContent, setHeaderContent] = useState<ReactNode>(null);
  const [sidePanelContent, setSidePanelContent] = useState<ReactNode>(null);
  const setters = useMemo(() => ({ setHeaderContent, setSidePanelContent }), []);
  const content = useMemo(() => ({ headerContent, sidePanelContent }), [headerContent, sidePanelContent]);
  return (
    <LayoutSlotSettersContext.Provider value={setters}>
      <LayoutSlotContentContext.Provider value={content}>{children}</LayoutSlotContentContext.Provider>
    </LayoutSlotSettersContext.Provider>
  );
}

/** Its chunk is fetched with the first question. */
function PaymentQuestion() {
  if (!useQuestion()) return null;
  return (
    <Suspense fallback={null}>
      <PaymentQuestionCard />
    </Suspense>
  );
}

function Header() {
  const { headerContent } = useContext(LayoutSlotContentContext);
  return <header>{headerContent}</header>;
}

function MainWithSidePanel() {
  const { sidePanelContent } = useContext(LayoutSlotContentContext);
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
      <>
        <WebSocketProvider />
        <Suspense fallback={<AppLoader fullScreen />}>
          <OnboardingWizard />
        </Suspense>
      </>
    );
  }

  return (
    <div className={styles.layout}>
      <WebSocketProvider />
      <Navbar />
      <LayoutSlotsProvider>
        <Header />
        <MainWithSidePanel />
        <PaymentQuestion />
      </LayoutSlotsProvider>
    </div>
  );
}

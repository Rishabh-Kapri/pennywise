import { useEffect, useMemo, useRef } from 'react';
import { Link } from 'react-router-dom';
import { Plus } from '@phosphor-icons/react';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { takeStarted } from '@/app/startup';
import { Button, buttonClassName } from '@/components/common';
import { fetchAllAccounts } from '@/features/accounts/store/accountSlice';
import DateSelector from '@/features/budget/components/DateSelector';
import { selectSelectedMonth, setSelectedMonth } from '@/features/budget/store/budgetSlice';
import { fetchAllCategoryGroups, fetchInflowAmount } from '@/features/category/store/categorySlice';
import { GettingStartedChecklist } from '@/features/onboarding/components/GettingStartedChecklist';
import { selectGroupTreatments } from '@/features/reports/store/reportSlice';
import { EditOnly } from '@/features/sharing/EditOnly';
import { LoadingState } from '@/utils';
import { getCurrentMonthKey } from '@/utils/date.utils';
import { monthlyFlow } from '../../monthlyFlow';
import { fetchDashboardActivity, fetchDashboardCashFlow } from '../../store/dashboardSlice';
import CashFlowCard from '../CashFlowCard/CashFlowCard';
import RecentActivity from '../RecentActivity/RecentActivity';
import SpendingCard from '../SpendingCard/SpendingCard';
import { BudgetCard } from './BudgetCard';
import { Accounts, ComingUp } from './Current';
import { Pending } from './Parts';
import styles from './Dashboard.module.css';

export default function Dashboard() {
  const dispatch = useAppDispatch();
  const name = useAppSelector((state) => state.auth.user?.name?.trim().split(/\s+/)[0]);
  const budgetId = useAppSelector((state) => state.budgets.selectedBudget?.id);
  const month = useAppSelector(selectSelectedMonth);
  const { revision, cashFlow, cashFlowLoading } = useAppSelector((state) => state.dashboard);
  const treatments = useAppSelector(selectGroupTreatments);
  const flow = useMemo(
    () => (cashFlow?.endMonth === month ? monthlyFlow(cashFlow, treatments) : null),
    [month, cashFlow, treatments],
  );
  const current = getCurrentMonthKey();
  const loaded = useRef<{ month: string; revision: number }>(null);

  useEffect(() => {
    if (!budgetId || !month) return;
    const previous = loaded.current;
    if (previous?.month === month && previous.revision === revision) return;
    loaded.current = { month, revision };
    if (!previous && takeStarted('dashboard') && revision === 0) return;
    dispatch(fetchDashboardActivity(month));
    dispatch(fetchDashboardCashFlow(month));

    // The month listener loads categories. Only a transaction change or a
    // fresh visit can also change the live balances and Ready to Assign.
    if (previous?.revision === revision) return;
    dispatch((_, getState) => {
      const { accounts, categories } = getState();
      if (previous || accounts.loading !== LoadingState.PENDING) void dispatch(fetchAllAccounts());
      if (previous || categories.inflowLoading !== LoadingState.PENDING) void dispatch(fetchInflowAmount());
      if (previous || !categories.groupsRequestId) void dispatch(fetchAllCategoryGroups(month));
    });
  }, [budgetId, dispatch, month, revision]);

  const waiting = (
    <Pending
      label="cash flow"
      failed={cashFlowLoading === LoadingState.ERROR}
      retry={() => dispatch(fetchDashboardCashFlow(month))}
      height={270}
    />
  );
  const refreshing = cashFlowLoading === LoadingState.PENDING;
  const showFlow = flow && cashFlowLoading !== LoadingState.ERROR;
  return (
    <div className={styles.container}>
      <div className={styles.inner}>
        <header className={styles.header}>
          <h1>
            {name ? (
              <>
                Hello, <span>{name}</span>
              </>
            ) : (
              'Monthly overview'
            )}
          </h1>
          <div className={styles.controls}>
            {month !== current && (
              <Button size="sm" variant="link" onClick={() => dispatch(setSelectedMonth(current))}>
                This month
              </Button>
            )}
            <DateSelector />
          </div>
          <EditOnly>
            <Link
              to="/transactions"
              aria-label="Add transaction"
              state={{ prefill: month === current ? {} : { date: `${month}-01` } }}
              className={buttonClassName({ variant: 'primary', size: 'lg', className: styles.add })}
            >
              <Plus size={16} weight="bold" />{' '}
              <span>
                Add<span> transaction</span>
              </span>
            </Link>
          </EditOnly>
        </header>
        <GettingStartedChecklist />
        <div className={styles.grid}>
          <div className={styles.column}>
            <Accounts />
            {showFlow ? (
              <CashFlowCard flow={flow} refreshing={refreshing} />
            ) : (
              <div className={styles.loading}>{waiting}</div>
            )}
            <RecentActivity month={month} />
            <ComingUp revision={revision} />
          </div>
          <div className={styles.column}>
            {showFlow && <SpendingCard key={month} flow={flow} refreshing={refreshing} />}
            <BudgetCard key={month} month={month} />
          </div>
        </div>
      </div>
    </div>
  );
}

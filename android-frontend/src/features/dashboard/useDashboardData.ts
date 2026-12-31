import { useEffect, useRef, useState } from 'react';
import { useAppDispatch, useAppSelector } from '../../app/hooks';
import { fetchAllAccounts } from '../accounts/store/accountSlice';
import { fetchAllCategoryGroups, fetchInflowAmount } from '../category/store/categorySlice';
import { fetchDashboardActivity, fetchDashboardCashFlow } from './store/dashboardSlice';

/** Loads what the dashboard shows, again whenever a transaction changes. */
export function useDashboardData() {
  const dispatch = useAppDispatch();
  const budgetId = useAppSelector((state) => state.budgets.selectedBudget?.id);
  const month = useAppSelector((state) => state.budgets.selectedMonth);
  const revision = useAppSelector((state) => state.dashboard.revision);
  const error = useAppSelector((state) => state.dashboard.cashFlowError ?? state.dashboard.activityError);
  const loading = useAppSelector(
    (state) => state.dashboard.activityLoading === 'pending' || state.dashboard.cashFlowLoading === 'pending'
  );
  // The spinner is for a pull; the reload at launch happens behind the last visit's figures.
  const [pulled, setPulled] = useState(false);
  useEffect(() => {
    if (!loading) setPulled(false);
  }, [loading]);

  const lastRevision = useRef(revision);
  useEffect(() => {
    if (!budgetId || !month || revision === lastRevision.current) return;
    lastRevision.current = revision;
    dispatch(fetchAllCategoryGroups(month));
    dispatch(fetchAllAccounts());
    dispatch(fetchInflowAmount());
  }, [dispatch, budgetId, month, revision]);

  // balance history walks back from the current balances through the
  // activity, so both reload together whenever a transaction changes
  useEffect(() => {
    if (!budgetId) return;
    dispatch(fetchDashboardActivity());
  }, [dispatch, budgetId, revision]);

  useEffect(() => {
    if (!budgetId || !month) return;
    dispatch(fetchDashboardCashFlow(month));
  }, [dispatch, budgetId, month, revision]);

  const refresh = () => {
    setPulled(true);
    dispatch(fetchAllAccounts());
    dispatch(fetchInflowAmount());
    if (month) dispatch(fetchAllCategoryGroups(month));
    dispatch(fetchDashboardActivity());
    if (month) dispatch(fetchDashboardCashFlow(month));
  };

  return { error, refreshing: pulled && loading, refresh };
}

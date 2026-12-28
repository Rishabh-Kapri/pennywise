import { useMemo } from 'react';
import { useAppSelector } from '../../app/hooks';
import { summarizeCashFlow } from './cashFlow';

export function useCashFlowSummary() {
  const report = useAppSelector((state) => state.reports.cashFlow);
  const loading = useAppSelector((state) => state.reports.cashFlowLoading);
  const treatments = useAppSelector((state) => state.reports.groupTreatments);
  const summary = useMemo(() => (report ? summarizeCashFlow(report, treatments) : null), [report, treatments]);
  return { summary, loading: loading === 'pending' || loading === 'idle' };
}

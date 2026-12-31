import { lazy, Suspense, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { ArrowDownLeft, ArrowUpRight, Info } from '@phosphor-icons/react';
import { useAppDispatch } from '@/app/hooks';
import { Button, IconButton, Popover, Skeleton } from '@/components/common';
import { setRange, setReportFilters } from '@/features/reports/store/reportSlice';
import { EMPTY_REPORT_FILTERS } from '@/features/reports/types/report.types';
import { formatBudgetAmount } from '@/utils/format';
import type { MonthlyFlow } from '../../monthlyFlow';
import styles from './CashFlowCard.module.css';

const FlowChart = lazy(() => import('./FlowChart'));

function Breakdown({ flow }: { flow: MonthlyFlow }) {
  const trigger = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false);
  const entries: [string, number][] = [
    ['Earned income', flow.income],
    ['Spending', -flow.spending],
    ['Saved and invested', -flow.invested],
    ['Withdrawn', flow.withdrawn],
    ['Debt payments', -flow.debtPaid],
    ['Borrowed', flow.borrowed],
  ];
  return (
    <>
      <IconButton
        ref={trigger}
        icon={<Info size={17} />}
        label="How net cash flow is calculated"
        size="sm"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      />
      <Popover
        id="cash-flow-details"
        isOpen={open}
        triggerRef={trigger}
        onClose={() => setOpen(false)}
        width={288}
        alignment="end"
      >
        <div className={styles.breakdown}>
          <strong>Net cash flow</strong>
          {entries.map(([name, amount]) => (
            <div key={name}>
              <span>{name}</span>
              <strong>
                {amount > 0 && '+'}
                {formatBudgetAmount(amount)}
              </strong>
            </div>
          ))}
          <p>Opening balances and transfers between budget accounts are excluded.</p>
        </div>
      </Popover>
    </>
  );
}

interface CashFlowCardProps {
  flow: MonthlyFlow;
  refreshing: boolean;
}

export default function CashFlowCard({ flow, refreshing }: CashFlowCardProps) {
  const dispatch = useAppDispatch();
  const navigate = useNavigate();
  const openReport = () => {
    dispatch(setRange({ range: { startMonth: flow.month, endMonth: flow.month }, preset: 'custom' }));
    dispatch(setReportFilters(EMPTY_REPORT_FILTERS));
    navigate('/reports');
  };
  const change = (flow.change > 0 ? '+' : '') + formatBudgetAmount(flow.change);
  const hasTrend = flow.trend.some((point) => point.income !== 0 || point.spending !== 0);

  return (
    <section className={styles.hero} aria-label="Cash flow" aria-busy={refreshing}>
      <h2 className={styles.hidden}>Cash flow</h2>
      <div className={styles.summary}>
        <dl className={styles.stats} key={flow.month}>
          <div>
            <dt>
              <ArrowDownLeft weight="bold" /> Earned income
            </dt>
            <dd key={flow.income}>{formatBudgetAmount(flow.income)}</dd>
          </div>
          <div>
            <dt>
              <ArrowUpRight weight="bold" /> Spending
            </dt>
            <dd key={flow.spending}>{formatBudgetAmount(flow.spending)}</dd>
          </div>
          <div className={styles.net}>
            <dt>
              Net cash flow <Breakdown flow={flow} />
            </dt>
            <dd key={change}>{change}</dd>
          </div>
        </dl>
        <div className={styles.actions}>
          <Button variant="link" onClick={openReport}>
            View report <ArrowUpRight size={15} weight="bold" />
          </Button>
        </div>
      </div>
      <div className={styles.chart} role="group" aria-label="6-month trend">
        {hasTrend ? (
          <Suspense fallback={<Skeleton variant="rectangular" height={174} />}>
            <FlowChart data={flow.trend} />
          </Suspense>
        ) : (
          <p>No income or spending in these six months.</p>
        )}
      </div>
    </section>
  );
}

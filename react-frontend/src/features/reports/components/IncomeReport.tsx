import type { ReactNode } from 'react';
import { HandCoins, ProhibitInset } from '@phosphor-icons/react';
import { Card } from '@/components/common/Card/Card';
import { formatCurrency } from '@/utils/format';
import { formatPercent, shareOfIncome, type CashFlowSummary, type IncomeSourceSummary } from '../cashFlow';
import { useCashFlowSummary } from '../hooks/useCashFlowSummary';
import { COLORS, SERIES } from '../chartTheme';
import { StackedTrendCard } from './ReportCharts';
import { EmptyState, ReportStack, RowBar, Swatch } from './ReportParts';
import styles from './IncomeReport.module.css';

// The income chart stacks fewer series than spending: past five sources the
// bars stop being readable.
const MAX_SOURCES = 5;

export default function IncomeReport() {
  const { summary, loading } = useCashFlowSummary();

  if (!summary) {
    return <EmptyState>{loading ? 'Loading income…' : 'No data in the selected period'}</EmptyState>;
  }

  const named = summary.incomeSources.slice(
    0,
    summary.incomeSources.length > MAX_SOURCES ? MAX_SOURCES - 1 : MAX_SOURCES,
  );
  const rest = summary.incomeSources.slice(named.length);
  const colorOf = (source: IncomeSourceSummary) => {
    const i = named.indexOf(source);
    return i === -1 ? COLORS.other : SERIES[i];
  };

  return (
    <ReportStack>
      {summary.incomeSources.length > 0 ? (
        <>
          <SourcesCard summary={summary} colorOf={colorOf} />
          <StackedTrendCard
            title="Income by month"
            height={280}
            months={summary.months}
            named={named.map((source, i) => ({ ...source, color: SERIES[i] }))}
            rest={rest}
            rows={[
              ...summary.incomeSources.map(({ id, name, monthly }) => ({ key: id, label: name, monthly })),
              { key: 'total', label: 'Total', monthly: summary.incomeMonthly, emphasis: true },
            ]}
          />
        </>
      ) : (
        <Card title="Income sources" icon={<HandCoins size={18} />}>
          <EmptyState>No earned income in the selected period</EmptyState>
        </Card>
      )}
      <NotIncomeCard summary={summary} />
    </ReportStack>
  );
}

function SourcesCard({
  summary,
  colorOf,
}: {
  summary: CashFlowSummary;
  colorOf: (source: IncomeSourceSummary) => string;
}) {
  const monthCount = Math.max(summary.months.length, 1);
  const max = Math.max(...summary.incomeSources.map((source) => source.total), 1);

  return (
    <Card title="Income sources" icon={<HandCoins size={18} />}>
      <ul className={styles.list}>
        <li className={styles.headRow} aria-hidden="true">
          <span>Source</span>
          <span />
          <span className={styles.num}>Total</span>
          <span className={styles.num}>Share</span>
          <span className={styles.num}>Per month</span>
          <span className={styles.num}>Months paid</span>
        </li>
        {summary.incomeSources.map((source) => (
          <li key={source.id} className={styles.row}>
            <span className={styles.name}>
              <Swatch color={colorOf(source)} />
              <span className={styles.nameText}>{source.name}</span>
            </span>
            <RowBar value={source.total} max={max} color={colorOf(source)} />
            <span className={`${styles.num} ${styles.strong}`}>{formatCurrency(source.total)}</span>
            <span className={styles.num}>{formatPercent(shareOfIncome(source.total, summary.income))}</span>
            <span className={styles.num}>{formatCurrency(source.total / monthCount)}</span>
            <span className={styles.num}>
              {source.activeMonths} of {summary.months.length}
            </span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

/** Money that reached the budget without being earned. */
function NotIncomeCard({ summary }: { summary: CashFlowSummary }) {
  const withdrawals = summary.assetAccounts.filter((account) => account.in > 0.5);
  const borrowing = summary.debtAccounts.filter((account) => account.in > 0.5);
  if (withdrawals.length === 0 && borrowing.length === 0 && summary.opening <= 0) return null;

  return (
    <Card title="Came in, but not counted as income" icon={<ProhibitInset size={18} />}>
      <p className={styles.help}>
        This money landed in your budget accounts, but it wasn't earned, so it's left out of income and the spend rate.
      </p>
      <ul className={styles.plainList}>
        {withdrawals.map((account) => (
          <NotIncomeRow key={account.id} color={COLORS.invested} amount={account.in}>
            Taken out of {account.name}
            {account.recategorizedCount > 0 && (
              <span className={styles.subtle}> · {account.recategorizedCount} filed under a category</span>
            )}
          </NotIncomeRow>
        ))}
        {borrowing.map((account) => (
          <NotIncomeRow key={account.id} color={COLORS.debt} amount={account.in}>
            Borrowed from {account.name}
          </NotIncomeRow>
        ))}
        {summary.opening > 0 && (
          <NotIncomeRow color={COLORS.cash} amount={summary.opening}>
            Opening balances
          </NotIncomeRow>
        )}
      </ul>
    </Card>
  );
}

function NotIncomeRow({ color, amount, children }: { color: string; amount: number; children: ReactNode }) {
  return (
    <li className={styles.plainRow}>
      <span className={styles.name}>
        <Swatch color={color} />
        <span className={styles.nameText}>{children}</span>
      </span>
      <span className={`${styles.num} ${styles.strong}`}>{formatCurrency(amount)}</span>
    </li>
  );
}

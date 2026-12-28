import type { ReactNode } from 'react';
import { Bar, BarChart, ReferenceLine, Tooltip } from 'recharts';
import { Bank, PiggyBank } from '@phosphor-icons/react';
import { Card } from '@/components/common/Card/Card';
import { formatCurrency } from '@/utils/format';
import { monthLabel, type AccountFlowSummary, type CashFlowSummary } from '../cashFlow';
import { useCashFlowSummary } from '../hooks/useCashFlowSummary';
import { COLORS, CURSOR_FILL } from '../chartTheme';
import { ChartFrame, MonthAxes, TrendCard } from './ReportCharts';
import { EmptyState, ReportStack, Stat, StatRow, TooltipCard } from './ReportParts';
import styles from './InvestingReport.module.css';

function signed(value: number) {
  const rounded = Math.round(value);
  if (rounded === 0) return formatCurrency(0);
  return `${rounded < 0 ? '−' : '+'}${formatCurrency(rounded)}`;
}

export default function InvestingReport() {
  const { summary, loading } = useCashFlowSummary();

  if (!summary) {
    return <EmptyState>{loading ? 'Loading investments…' : 'No data in the selected period'}</EmptyState>;
  }
  if (summary.invested <= 0 && summary.withdrawn <= 0 && summary.debtAccounts.length === 0) {
    return (
      <EmptyState>
        No money moved to or from asset accounts in this period. Transfers to an asset account (mutual funds, stocks, an
        FD) show up here.
      </EmptyState>
    );
  }

  const net = summary.invested - summary.withdrawn;

  return (
    <ReportStack>
      <StatRow>
        <Stat
          label="Put in"
          color={COLORS.invested}
          value={summary.invested}
          detail={
            summary.savedInGroups > 0
              ? `Includes ${formatCurrency(summary.savedInGroups)} from saving groups`
              : 'Moved into asset accounts'
          }
        />
        <Stat label="Taken out" value={summary.withdrawn} detail="Moved back into your budget accounts" />
        <Stat
          label={net >= 0 ? 'Net invested' : 'Net withdrawn'}
          value={Math.abs(net)}
          detail={net >= 0 ? 'Your investments grew by this much in new money' : 'More came out than went in'}
        />
      </StatRow>

      <MonthlyCard summary={summary} />
      <AccountsCard summary={summary} />
      {summary.debtAccounts.length > 0 && <DebtCard accounts={summary.debtAccounts} />}
    </ReportStack>
  );
}

interface MonthDatum {
  month: string;
  invested: number;
  withdrawn: number;
  net: number;
}

function MonthlyCard({ summary }: { summary: CashFlowSummary }) {
  const data: MonthDatum[] = summary.months.map((month) => {
    const invested = summary.investedMonthly[month] ?? 0;
    const withdrawn = summary.withdrawnMonthly[month] ?? 0;
    return { month, invested, withdrawn, net: invested - withdrawn };
  });

  return (
    <TrendCard
      title="Net invested by month"
      months={summary.months}
      rows={[
        { key: 'in', label: 'Put in', monthly: summary.investedMonthly },
        { key: 'out', label: 'Taken out', monthly: summary.withdrawnMonthly },
        { key: 'net', label: 'Net', monthly: Object.fromEntries(data.map((d) => [d.month, d.net])), emphasis: true },
      ]}
    >
      <p className={styles.help}>
        Above the line: more went in than came out. Below: you drew on your investments.
      </p>
      <ChartFrame height={260}>
        <BarChart data={data} barCategoryGap="24%">
          <MonthAxes baseline={false} />
          <ReferenceLine y={0} stroke="var(--color-border)" />
          <Tooltip
            cursor={{ fill: CURSOR_FILL }}
            content={({ active, payload }) => {
              const datum = payload?.[0]?.payload as MonthDatum | undefined;
              if (!active || !datum) return null;
              return (
                <TooltipCard
                  title={monthLabel(datum.month)}
                  rows={[
                    { name: 'Put in', value: formatCurrency(datum.invested) },
                    { name: 'Taken out', value: formatCurrency(datum.withdrawn) },
                  ]}
                  footer={`Net ${signed(datum.net)}`}
                />
              );
            }}
          />
          <Bar
            dataKey="net"
            name="Net invested"
            fill={COLORS.invested}
            radius={4}
            maxBarSize={24}
            isAnimationActive={false}
          />
        </BarChart>
      </ChartFrame>
    </TrendCard>
  );
}

interface FlowRow {
  id: string;
  name: string;
  closed?: boolean;
  hint?: ReactNode;
  put: number;
  taken: number;
  net: number;
}

function FlowTable({ heads, rows }: { heads: [put: string, taken: string, net: string]; rows: FlowRow[] }) {
  return (
    <table className={styles.table}>
      <thead>
        <tr>
          <th className={styles.nameCol}>Account</th>
          {heads.map((head) => (
            <th key={head}>{head}</th>
          ))}
        </tr>
      </thead>
      <tbody>
        {rows.map((row) => (
          <tr key={row.id}>
            <td className={styles.nameCol}>
              <span className={styles.accountName}>{row.name}</span>
              {row.closed && <span className={styles.tag}>Closed</span>}
              {row.hint && <span className={styles.hint}>{row.hint}</span>}
            </td>
            <td>{formatCurrency(row.put)}</td>
            <td>{formatCurrency(row.taken)}</td>
            <td className={styles.strong}>{signed(row.net)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}

const accountRow = (account: AccountFlowSummary): FlowRow => ({
  id: account.id,
  name: account.name,
  closed: account.closed,
  put: account.out,
  taken: account.in,
  net: account.out - account.in,
});

function AccountsCard({ summary }: { summary: CashFlowSummary }) {
  const accounts = summary.assetAccounts.map((account) => ({
    ...accountRow(account),
    hint: account.recategorizedCount > 0 && (
      <>
        {account.recategorizedCount} withdrawal{account.recategorizedCount === 1 ? '' : 's'} (
        {formatCurrency(account.recategorizedAmount)}) filed under a category, counted here anyway
      </>
    ),
  }));
  const savingGroups = summary.groups
    .filter((group) => group.treatment === 'saving')
    .map((group) => ({
      id: group.id,
      name: group.name,
      hint: 'Category group counted as saving',
      put: Math.max(group.total, 0),
      taken: Math.max(-group.total, 0),
      net: group.total,
    }));

  return (
    <Card title="By account" icon={<PiggyBank size={18} />}>
      <FlowTable heads={['Put in', 'Taken out', 'Net']} rows={[...accounts, ...savingGroups]} />
    </Card>
  );
}

function DebtCard({ accounts }: { accounts: AccountFlowSummary[] }) {
  return (
    <Card title="Loans & debt" icon={<Bank size={18} />}>
      <FlowTable heads={['Paid', 'Borrowed', 'Net repaid']} rows={accounts.map(accountRow)} />
    </Card>
  );
}

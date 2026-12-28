import { Fragment, useState } from 'react';
import { CaretDown, CaretRight, ListBullets } from '@phosphor-icons/react';
import { useAppDispatch } from '@/app/hooks';
import { Card } from '@/components/common/Card/Card';
import { formatCurrency } from '@/utils/format';
import {
  defaultTreatment,
  formatPercent,
  shareOfIncome,
  type CashFlowSummary,
  type GroupSummary,
} from '../cashFlow';
import { useCashFlowSummary } from '../hooks/useCashFlowSummary';
import { setGroupTreatment } from '../store/reportSlice';
import type { GroupTreatment } from '../types/report.types';
import { COLORS, SERIES } from '../chartTheme';
import { StackedTrendCard } from './ReportCharts';
import { EmptyState, ReportStack, RowBar, Swatch, type MonthTableRow } from './ReportParts';
import { Options } from '@/components/common';
import styles from './SpendingReport.module.css';

const TREATMENT_OPTIONS: { value: GroupTreatment; label: string }[] = [
  { value: 'spending', label: 'Spending' },
  { value: 'oneOff', label: 'One-off' },
  { value: 'saving', label: 'Saving' },
];

/** Top spending groups keep a fixed series color; the rest fold into Other. */
function colorGroups(groups: GroupSummary[]): Map<string, string> {
  const colors = new Map<string, string>();
  const spent = groups.filter((group) => group.treatment !== 'saving' && group.total > 0);
  const named = spent.length > SERIES.length ? SERIES.length - 1 : SERIES.length;
  spent.forEach((group, i) => colors.set(group.id, i < named ? SERIES[i] : COLORS.other));
  return colors;
}

export default function SpendingReport() {
  const { summary, loading } = useCashFlowSummary();

  if (!summary) {
    return <EmptyState>{loading ? 'Loading spending…' : 'No data in the selected period'}</EmptyState>;
  }
  if (summary.groups.length === 0) {
    return <EmptyState>No spending in the selected period</EmptyState>;
  }

  const colors = colorGroups(summary.groups);

  return (
    <ReportStack>
      <GroupsCard summary={summary} colors={colors} />
      <TrendCard summary={summary} colors={colors} />
    </ReportStack>
  );
}

function GroupsCard({ summary, colors }: { summary: CashFlowSummary; colors: Map<string, string> }) {
  const dispatch = useAppDispatch();
  const [expanded, setExpanded] = useState<Set<string>>(new Set());
  const monthCount = Math.max(summary.months.length, 1);
  const spent = summary.groups.filter((group) => group.treatment !== 'saving');
  const saving = summary.groups.filter((group) => group.treatment === 'saving');
  // scale bars to everyday groups so one huge one-off doesn't flatten the rest
  const everyday = summary.groups.filter((group) => group.treatment === 'spending');
  const max = Math.max(...(everyday.length > 0 ? everyday : summary.groups).map((group) => group.total), 1);

  const toggle = (id: string) =>
    setExpanded((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });

  const changeTreatment = (group: GroupSummary, treatment: GroupTreatment) =>
    dispatch(
      setGroupTreatment({
        groupId: group.id,
        // picking the name-based guess drops the override
        treatment: treatment === defaultTreatment(group.id, group.name) ? null : treatment,
      }),
    );

  const renderGroup = (group: GroupSummary) => {
    const open = expanded.has(group.id);
    const color = group.treatment === 'saving' ? COLORS.invested : (colors.get(group.id) ?? COLORS.other);
    return (
      <Fragment key={group.id}>
        <li className={styles.row} data-treatment={group.treatment}>
          <button
            type="button"
            className={styles.name}
            aria-expanded={open}
            onClick={() => toggle(group.id)}
            disabled={group.categories.length === 0}
          >
            {open ? <CaretDown size={13} /> : <CaretRight size={13} />}
            <Swatch color={color} />
            <span className={styles.nameText}>{group.name}</span>
            {group.treatment === 'oneOff' && <span className={styles.tag}>One-off</span>}
          </button>
          <select
            className={styles.treatment}
            value={group.treatment}
            aria-label={`Count ${group.name} as`}
            title={group.isDefault ? 'Guessed from the group name' : 'Your choice'}
            onChange={(e) => changeTreatment(group, e.target.value as GroupTreatment)}
          >
            <Options items={TREATMENT_OPTIONS} />
          </select>
          <RowBar value={group.total} max={max} color={color} />
          <span className={styles.amount}>{formatSigned(group.total)}</span>
          <span className={styles.share}>{formatPercent(shareOfIncome(group.total, summary.income))}</span>
          <span className={styles.average}>{formatSigned(group.total / monthCount)}</span>
        </li>
        {open &&
          group.categories.map((category) => (
            <li key={category.id} className={styles.subRow}>
              <span className={styles.subName}>{category.name}</span>
              <span />
              <RowBar value={category.total} max={max} color={color} />
              <span className={styles.amount}>{formatSigned(category.total)}</span>
              <span className={styles.share}>{formatPercent(shareOfIncome(category.total, summary.income))}</span>
              <span className={styles.average}>{formatSigned(category.total / monthCount)}</span>
            </li>
          ))}
      </Fragment>
    );
  };

  return (
    <Card title="Spending by group" icon={<ListBullets size={18} />}>
      <p className={styles.help}>
        Mark groups that won't recur (a house, a wedding) as <strong>One-off</strong> to see your everyday spend rate,
        and groups that are really money set aside as <strong>Saving</strong> to count them with your investments.
      </p>
      <ul className={styles.list}>
        <li className={styles.headRow} aria-hidden="true">
          <span>Group</span>
          <span>Counts as</span>
          <span />
          <span className={styles.amount}>Total</span>
          <span className={styles.share}>Of income</span>
          <span className={styles.average}>Per month</span>
        </li>
        {spent.map(renderGroup)}
        {saving.length > 0 && (
          <>
            <li className={styles.sectionRow}>Counted as saving</li>
            {saving.map(renderGroup)}
          </>
        )}
      </ul>
    </Card>
  );
}

function formatSigned(value: number) {
  const rounded = Math.round(value);
  return `${rounded < 0 ? '−' : ''}${formatCurrency(rounded)}`;
}

function TrendCard({ summary, colors }: { summary: CashFlowSummary; colors: Map<string, string> }) {
  const spent = summary.groups.filter((group) => group.treatment !== 'saving');
  const named = spent.filter((group) => colors.get(group.id) !== COLORS.other && colors.has(group.id));
  const rest = spent.filter((group) => !named.includes(group));

  const tableRows: MonthTableRow[] = spent.flatMap((group) => [
    { key: group.id, label: group.name, monthly: group.monthly, emphasis: true },
    ...group.categories.map((category) => ({
      key: `${group.id}:${category.id}`,
      label: category.name,
      monthly: category.monthly,
      indent: true,
    })),
  ]);

  return (
    <StackedTrendCard
      title="Spending trend"
      height={300}
      months={summary.months}
      named={named.map((group) => ({ ...group, color: colors.get(group.id)! }))}
      rest={rest}
      rows={tableRows}
    />
  );
}

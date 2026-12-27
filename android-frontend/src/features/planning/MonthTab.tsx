import { EditOnly } from '../sharing/EditOnly';
import { useState } from 'react';
import { Pressable, View } from 'react-native';
import { ChevronLeft, ChevronRight } from 'lucide-react-native';
import { useAppDispatch } from '../../app/hooks';
import { AppText } from '../../components/AppText';
import { CircleButton } from '../../components/Blocks';
import { Button } from '../../components/Button';
import { Card } from '../../components/Card';
import { Legend, Stat } from '../../components/charts';
import { ErrorNote, PillButton } from '../../components/Form';
import { chartColors, colors } from '../../theme';
import { apiClient } from '../../utils/api';
import { formatCurrency, formatDayMonth, getCurrentMonthKey, getSelectedMonthInHumanFormat, shiftMonth, todayKey } from '../../utils/date';
import { fetchAllCategoryGroups, fetchInflowAmount } from '../category/store/categorySlice';
import {
  changeText,
  comparedLines,
  monthTotals,
  overspentLines,
  planned,
  type MonthDetail,
  type MonthLine,
  type MonthReview
} from './monthReview';
import { planStyles as styles } from './planStyles';
import { useResource } from './useResource';

function Row({ label, date, amount }: { label: string; date: string; amount: string }) {
  return (
    <View style={styles.row}>
      <AppText variant="caption" style={styles.grow}>
        {label} · {formatDayMonth(date)}
      </AppText>
      <AppText variant="caption" tabular>
        {amount}
      </AppText>
    </View>
  );
}

function Detail({ month, id }: { month: string; id: string }) {
  const { data, error } = useResource<MonthDetail>(`planning/months/${month}/categories/${id}`);
  return (
    <View style={styles.detail}>
      {data ? null : <AppText variant="caption">{error || 'Loading…'}</AppText>}
      {data?.changes.map((c, i) => (
        <Row
          key={i}
          label={changeText(c)}
          date={todayKey(new Date(c.at))}
          amount={(c.amount < 0 ? '−' : '+') + formatCurrency(Math.abs(c.amount))}
        />
      ))}
      {data?.transactions.map((t) => (
        <Row key={t.id} label={t.payee || t.account} date={t.date} amount={formatCurrency(-t.amount)} />
      ))}
      {data && !data.changes.length && !data.transactions.length ? <AppText variant="caption">Nothing recorded.</AppText> : null}
    </View>
  );
}

function PlanLine({ review, line, max }: { review: MonthReview; line: MonthLine; max: number }) {
  const [open, setOpen] = useState(false);
  const plan = planned(review, line);
  const over = line.spent - plan;
  const width = (value: number) => `${Math.min(100, (Math.max(value, 0) / max) * 100)}%` as const;
  return (
    <Pressable accessibilityRole="button" accessibilityState={{ expanded: open }} style={styles.line} onPress={() => setOpen(!open)}>
      <View style={styles.row}>
        <AppText style={styles.grow}>{line.name}</AppText>
        <AppText tabular>{formatCurrency(line.spent)}</AppText>
      </View>
      <View style={styles.bar}>
        {over >= 1 ? <View style={[styles.barFill, { width: width(line.spent), backgroundColor: chartColors.oneOff }]} /> : null}
        <View style={[styles.barFill, { width: width(Math.min(line.spent, plan)) }]} />
        {plan > 0 ? <View style={[styles.barMark, { left: width(plan) }]} /> : null}
      </View>
      <AppText variant="caption" muted>
        {formatCurrency(plan)} planned
        {Math.abs(over) < 1 ? '' : ` · ${formatCurrency(Math.abs(over))} ${over > 0 ? 'over' : 'under'}`}
        {review.hasPlan && Math.abs(line.final - line.original) >= 1 ? ` · ended with ${formatCurrency(line.final)}` : ''}
        {Math.abs(line.opening) >= 1 ? ` · ${formatCurrency(line.opening)} carried in` : ''}
      </AppText>
      {open ? <Detail month={review.month} id={line.id} /> : null}
    </Pressable>
  );
}

/** A month from its plan to its spending, and covering what ended below zero. */
export function MonthTab() {
  const dispatch = useAppDispatch();
  const current = getCurrentMonthKey();
  const [month, setMonth] = useState(() => shiftMonth(current, -1));
  const h = useResource<MonthReview>(`planning/months/${month}`);
  const r = h.data;
  const over = r ? overspentLines(r) : [];
  const lines = r ? comparedLines(r) : [];
  const totals = r && monthTotals(r);
  const max = r ? Math.max(1, ...r.lines.map((l) => Math.max(l.spent, planned(r, l)))) : 1;
  const cover = async (line: MonthLine) => {
    if (!line.cover) return;
    const move = { from: line.cover.from, to: line.id, month, amountMinor: Math.round(line.cover.amount * 100) };
    if (!(await h.run(() => apiClient.post('categories/move', move)))) return;
    dispatch(fetchAllCategoryGroups(current));
    dispatch(fetchInflowAmount());
  };
  return (
    <>
      <View style={styles.row}>
        <CircleButton label="Previous month" onPress={() => setMonth(shiftMonth(month, -1))}>
          <ChevronLeft size={18} color={colors.text} />
        </CircleButton>
        <AppText style={styles.center}>{getSelectedMonthInHumanFormat(month)}</AppText>
        <CircleButton label="Next month" onPress={() => month < current && setMonth(shiftMonth(month, 1))}>
          <ChevronRight size={18} color={month < current ? colors.text : colors.faint} />
        </CircleButton>
      </View>
      {h.error ? <ErrorNote>{h.error}</ErrorNote> : null}
      {!r && !h.error ? <AppText muted>Loading…</AppText> : null}
      {r && totals && lines.length ? (
        <View style={styles.stats}>
          <Stat label="Planned" value={formatCurrency(totals.planned)} detail={r.hasPlan ? 'In the original plan' : 'Assigned. No original plan was saved'} />
          <Stat
            label="Spent"
            value={formatCurrency(totals.spent)}
            detail={r.hasPlan ? `${formatCurrency(totals.final)} assigned in the end` : undefined}
          />
        </View>
      ) : null}
      {over.length ? (
        <Card style={styles.block}>
          <AppText variant="heading">Ended below zero</AppText>
          <AppText variant="caption" muted>
            Cover these, or leave them. What’s left carries into the same category next month and isn’t taken from Ready to
            Assign as well.
          </AppText>
          {over.map((l) => (
            <View key={l.id} style={styles.row}>
              <View style={styles.grow}>
                <AppText>{l.name}</AppText>
                <AppText variant="caption" tone="danger" tabular>
                  {formatCurrency(l.closing)}
                </AppText>
                <AppText variant="caption" muted>
                  {l.cover
                    ? `${formatCurrency(l.cover.amount)} from ${l.cover.name} would leave it ${formatCurrency(l.cover.leaves)}`
                    : 'No category has money to spare.'}
                </AppText>
              </View>
              {l.cover ? <EditOnly><PillButton label="Cover" tone="primary" disabled={h.busy} onPress={() => void cover(l)} /></EditOnly> : null}
            </View>
          ))}
          {month < current ? (
            <EditOnly><Button
              size="sm"
              variant="ghost"
              disabled={h.busy || !!r?.reviewedAt}
              onPress={() => void h.run(() => apiClient.put(`planning/months/${month}/reviewed`, {}))}
            >
              {r?.reviewedAt ? 'Reviewed' : 'Leave the rest and finish'}
            </Button></EditOnly>
          ) : null}
        </Card>
      ) : null}
      {r && totals && lines.length ? (
        <Card style={styles.block}>
          <AppText variant="heading">Plan and spending</AppText>
          <Legend
            items={[
              { label: 'Within plan', color: colors.primary },
              { label: 'Over plan', color: chartColors.oneOff }
            ]}
          />
          <AppText variant="caption" muted>
            The mark on each bar is the plan.
          </AppText>
          {lines.map((l) => (
            <PlanLine key={l.id} review={r} line={l} max={max} />
          ))}
        </Card>
      ) : null}
      {r && !lines.length ? <AppText muted>Nothing was assigned or spent in this month.</AppText> : null}
    </>
  );
}

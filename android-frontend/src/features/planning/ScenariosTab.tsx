import { EditOnly } from '../sharing/EditOnly';
import { useState } from 'react';
import { View } from 'react-native';
import { useAppSelector } from '../../app/hooks';
import { AppText } from '../../components/AppText';
import { Button } from '../../components/Button';
import { Card } from '../../components/Card';
import { Legend, LineChart } from '../../components/charts';
import { ChoiceChips, ErrorNote, PillButton, SwitchRow, TextField } from '../../components/Form';
import { chartColors, colors } from '../../theme';
import { apiClient } from '../../utils/api';
import { addDays, formatCurrency, formatDayMonthYear, formatMonthShort, getSelectedMonthInHumanFormat, todayKey } from '../../utils/date';
import { DateField } from '../loans/screens/DateField';
import { planStyles as styles } from './planStyles';
import {
  comparePath,
  compareRows,
  itemsOfRows,
  newRow,
  newShortfalls,
  rowOf,
  type Comparison,
  type Row,
  type Scenario,
  type ScenarioItem
} from './scenarios';
import { useResource } from './useResource';

const say = { money: (v: number) => formatCurrency(v), month: getSelectedMonthInHumanFormat, day: formatDayMonthYear };

function Result({ items }: { items: ScenarioItem[] }) {
  const { data: c, error } = useResource<Comparison>(comparePath(items));
  const [at, setAt] = useState<number | null>(null);
  if (!c) return error ? <ErrorNote>{error}</ErrorNote> : <AppText muted>Working it out…</AppText>;
  // One point a week is enough for a year, and wide enough to tap.
  const points = c.live.balances.flatMap((balance, i) => {
    if (i % 7) return [];
    const day = addDays(c.from, i);
    return [{ key: day, label: formatMonthShort(day.slice(0, 7), false), values: { live: balance, with: c.with.balances[i] } }];
  });
  const picked = at === null ? undefined : points[at];
  const series = [
    { key: 'live', label: 'As planned', color: colors.primary },
    { key: 'with', label: 'What if', color: chartColors.spending }
  ];
  return (
    <Card style={styles.block}>
      <AppText variant="heading">Next to your plan</AppText>
      <Legend items={series.map((s) => ({ ...s, value: picked ? formatCurrency(picked.values[s.key as 'live' | 'with']) : undefined }))} />
      <AppText variant="caption" muted>
        {picked ? formatDayMonthYear(picked.key) : 'Tap the chart to see a day'}
      </AppText>
      <LineChart points={points} series={series} selected={at} onSelect={setAt} />
      {compareRows(c, say).map((r) => (
        <View key={r.label} style={styles.line}>
          <AppText variant="caption" muted>
            {r.label}
          </AppText>
          <View style={styles.row}>
            <AppText style={styles.grow} tabular>
              {r.live}
            </AppText>
            <AppText style={styles.grow} tabular tone={r.worse ? 'danger' : undefined}>
              {r.with}
            </AppText>
          </View>
        </View>
      ))}
      {newShortfalls(c).map((s) => (
        <AppText key={s.account} variant="caption" tone="danger">
          {s.account} would run {formatCurrency(s.amount)} short on {formatDayMonthYear(s.date)}.
        </AppText>
      ))}
      <AppText variant="caption" muted>
        Counts everything expected plus usual day-to-day spending. A one-off uses Ready to Assign first, then what goals have saved. A
        monthly cost uses what’s left each month first, then what goals get. Extra income isn’t given to goals on its own.
      </AppText>
    </Card>
  );
}

const WAYS = [
  { value: 'cost', label: 'Cost' },
  { value: 'income', label: 'Income' }
] as const;

function Editor({ from, onDone, h }: { from?: Scenario; onDone: () => void; h: ReturnType<typeof useResource<Scenario[]>> }) {
  const accounts = useAppSelector((state) => state.accounts.budgetAccounts).filter((a) => !a.closed);
  const [name, setName] = useState(from?.name ?? '');
  const [rows, setRows] = useState<Row[]>(() => from?.items.map(rowOf) ?? [newRow(todayKey())]);
  const [shown, setShown] = useState<ScenarioItem[] | undefined>(from?.items);
  const [planned, setPlanned] = useState<string[]>([]);
  const items = itemsOfRows(rows);
  const set = (n: number, change: Partial<Row>) => setRows(rows.map((r, i) => (i === n ? { ...r, ...change } : r)));
  const save = async () => {
    const body = { name: name.trim(), items };
    if (await h.run(() => (from ? apiClient.put(`planning/scenarios/${from.id}`, body) : apiClient.post('planning/scenarios', body)))) onDone();
  };
  const plan = async (i: ScenarioItem) => {
    const bill = { party: i.name, amount: -i.amount, dueDate: i.date, accountId: i.accountId };
    if (await h.run(() => apiClient.post('bills', bill))) setPlanned([...planned, i.name]);
  };
  const oneOffs = (shown ?? []).filter((i) => !i.monthly && i.amount < 0 && i.date >= todayKey());
  return (
    <>
      <Card style={styles.block}>
        <TextField label="What if" placeholder="We buy a car" maxLength={100} value={name} onChangeText={setName} />
        {rows.map((r, n) => (
          <View key={n} style={styles.detail}>
            <TextField label="Assumption" maxLength={100} value={r.name} onChangeText={(v) => set(n, { name: v })} />
            <ChoiceChips options={WAYS} value={r.way} onChange={(way) => set(n, { way })} />
            <TextField label="Amount ₹" keyboardType="decimal-pad" value={r.amount} onChangeText={(v) => set(n, { amount: v })} />
            <SwitchRow title="Every month" value={r.monthly} onChange={(monthly) => set(n, { monthly })} />
            <DateField label={r.monthly ? 'From' : 'On'} value={r.date} onChange={(v) => set(n, { date: v })} />
            {r.monthly ? (
              <>
                <DateField
                  label="Until (optional, the month counts)"
                  value={r.until ? `${r.until}-01` : ''}
                  onChange={(v) => v.slice(0, 7) >= r.date.slice(0, 7) && set(n, { until: v.slice(0, 7) })}
                />
                {r.until ? <PillButton label="No end" onPress={() => set(n, { until: '' })} /> : null}
              </>
            ) : null}
            <ChoiceChips
              options={[{ value: '', label: 'Main account' }, ...accounts.map((a) => ({ value: a.id ?? '', label: a.name }))]}
              value={r.accountId}
              onChange={(accountId) => set(n, { accountId })}
            />
            {rows.length > 1 ? <PillButton label="Remove" onPress={() => setRows(rows.filter((_, i) => i !== n))} /> : null}
          </View>
        ))}
        <Button size="sm" variant="ghost" disabled={rows.length >= 30} onPress={() => setRows([...rows, newRow(rows[rows.length - 1].date)])}>
          Add another
        </Button>
        <View style={styles.wrap}>
          <Button size="sm" disabled={!items} onPress={() => setShown(items)}>
            Compare
          </Button>
          <EditOnly><Button size="sm" variant="secondary" disabled={h.busy || !items || !name.trim()} onPress={() => void save()}>
            Save
          </Button></EditOnly>
          <Button size="sm" variant="ghost" onPress={onDone}>
            Close
          </Button>
        </View>
      </Card>
      {h.error ? <ErrorNote>{h.error}</ErrorNote> : null}
      {shown ? <Result items={shown} /> : null}
      {oneOffs.length ? (
        <Card style={styles.block}>
          <AppText variant="heading">Going ahead?</AppText>
          <AppText variant="caption" muted>
            Nothing above has changed your budget. You can add a one-off cost to Upcoming bills so the forecast counts it.
          </AppText>
          {oneOffs.map((i) => (
            <View key={i.name + i.date} style={styles.row}>
              <AppText style={styles.grow}>
                {i.name} · {formatCurrency(-i.amount)}
              </AppText>
              <EditOnly><PillButton
                label={planned.includes(i.name) ? 'Added' : 'Add to bills'}
                disabled={h.busy || planned.includes(i.name)}
                onPress={() => void plan(i)}
              /></EditOnly>
            </View>
          ))}
        </Card>
      ) : null}
    </>
  );
}

/** Trying a decision out. The live budget is never written to. */
export function ScenariosTab() {
  const h = useResource<Scenario[]>('planning/scenarios');
  const [open, setOpen] = useState<Scenario | 'new'>();
  if (open) return <Editor key={open === 'new' ? 'new' : open.id} from={open === 'new' ? undefined : open} h={h} onDone={() => setOpen(undefined)} />;
  return (
    <>
      <AppText muted>Try a decision out and see what it does to your cash, emergency fund and goals. Your budget stays as it is.</AppText>
      <Button size="sm" onPress={() => setOpen('new')}>
        Try something
      </Button>
      {h.error ? <ErrorNote>{h.error}</ErrorNote> : null}
      {h.data && !h.data.length ? <AppText muted>Nothing saved yet. Try a big purchase, a new EMI or a change in income.</AppText> : null}
      {h.data?.map((s) => (
        <Card key={s.id} style={styles.block}>
          <AppText variant="heading">{s.name}</AppText>
          {s.items.map((i, n) => (
            <View key={n} style={styles.row}>
              <AppText style={styles.grow}>{i.name}</AppText>
              <AppText tabular>
                {formatCurrency(i.amount, { signed: true })}
                {i.monthly ? ' a month' : ''}
              </AppText>
            </View>
          ))}
          <View style={styles.row}>
            <PillButton label="Open" onPress={() => setOpen(s)} />
            <EditOnly><PillButton label="Delete" disabled={h.busy} onPress={() => void h.run(() => apiClient.delete(`planning/scenarios/${s.id}`))} /></EditOnly>
          </View>
        </Card>
      ))}
    </>
  );
}

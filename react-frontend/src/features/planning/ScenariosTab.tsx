import { EditOnly } from '../sharing/EditOnly';
import { useState } from 'react';
import { useAppSelector } from '@/app/hooks';
import { Button, Field, Input, Select } from '@/components/common';
import { Card } from '@/components/common/Card/Card';
import { apiClient } from '@/utils/api';
import { getSelectedMonthInHumanFormat, getTodaysDate } from '@/utils/date.utils';
import { formatCurrency, formatSignedCurrency } from '@/utils/format';
import { shortDay } from '../owed/shortDay';
import { BalanceChart } from './BalanceChart';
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
  type ScenarioItem,
} from './scenarios';
import { useResource } from './useResource';
import styles from './Plan.module.css';

const say = { money: formatSignedCurrency, month: getSelectedMonthInHumanFormat, day: shortDay };

function Result({ items }: { items: ScenarioItem[] }) {
  const { data: c, error } = useResource<Comparison>(comparePath(items));
  if (!c) return <p className={styles.muted}>{error || 'Working it out…'}</p>;
  return (
    <Card title="Next to your plan">
      <BalanceChart from={c.from} balances={c.live.balances} compare={c.with.balances} names={['As planned', 'What if']} />
      <div className={styles.scrollX}>
        <table className={styles.table}>
          <thead>
            <tr>
              <th />
              <th>As planned</th>
              <th>What if</th>
            </tr>
          </thead>
          <tbody>
            {compareRows(c, say).map((r) => (
              <tr key={r.label}>
                <th>{r.label}</th>
                <td>{r.live}</td>
                <td className={r.worse ? styles.bad : undefined}>{r.with}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {newShortfalls(c).map((s) => (
        <p key={s.account} className={styles.bad}>
          {s.account} would run {formatCurrency(s.amount)} short on {shortDay(s.date)}.
        </p>
      ))}
      <p className={styles.muted}>
        Counts everything expected plus usual day-to-day spending. A one-off uses Ready to Assign first, then what goals have saved. A monthly cost
        uses what’s left each month first, then what goals get. Extra income isn’t given to goals on its own.
      </p>
    </Card>
  );
}

function Editor({ from, onDone, h }: { from?: Scenario; onDone: () => void; h: ReturnType<typeof useResource<Scenario[]>> }) {
  const accounts = useAppSelector((state) => state.accounts.budgetAccounts).filter((a) => !a.closed);
  const [name, setName] = useState(from?.name ?? '');
  const [rows, setRows] = useState<Row[]>(() => from?.items.map(rowOf) ?? [newRow(getTodaysDate())]);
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
  const oneOffs = (shown ?? []).filter((i) => !i.monthly && i.amount < 0 && i.date >= getTodaysDate());
  return (
    <>
      <Card title={from ? from.name : 'Try something'}>
        <form
          className={styles.block}
          aria-label="Scenario"
          onSubmit={(e) => {
            e.preventDefault();
            setShown(items);
          }}
        >
          <Field label="What if">
            {(id) => <Input id={id} maxLength={100} placeholder="We buy a car" value={name} onChange={(e) => setName(e.target.value)} />}
          </Field>
          {rows.map((r, n) => (
            <fieldset key={n} className={styles.assumption}>
              <Field label="Assumption">
                {(id) => <Input id={id} maxLength={100} value={r.name} onChange={(e) => set(n, { name: e.target.value })} />}
              </Field>
              <Field label="Amount ₹">
                {(id) => <Input id={id} inputMode="decimal" value={r.amount} onChange={(e) => set(n, { amount: e.target.value })} />}
              </Field>
              <Field label="Kind">
                {(id) => (
                  <Select
                    id={id}
                    value={`${r.way}${r.monthly ? '-monthly' : ''}`}
                    onChange={(e) =>
                      set(n, { way: e.target.value.startsWith('cost') ? 'cost' : 'income', monthly: e.target.value.endsWith('monthly') })
                    }
                  >
                    <option value="cost">One-off cost</option>
                    <option value="cost-monthly">Cost every month</option>
                    <option value="income">One-off income</option>
                    <option value="income-monthly">Income every month</option>
                  </Select>
                )}
              </Field>
              <Field label={r.monthly ? 'From' : 'On'}>
                {(id) => <Input id={id} type="date" value={r.date} onChange={(e) => set(n, { date: e.target.value })} />}
              </Field>
              {r.monthly && (
                <Field label="Until (optional)">
                  {(id) => (
                    <Input id={id} type="month" min={r.date.slice(0, 7)} value={r.until} onChange={(e) => set(n, { until: e.target.value })} />
                  )}
                </Field>
              )}
              <Field label="Account">
                {(id) => (
                  <Select id={id} value={r.accountId} onChange={(e) => set(n, { accountId: e.target.value })}>
                    <option value="">Main account</option>
                    {accounts.map((a) => (
                      <option key={a.id} value={a.id}>
                        {a.name}
                      </option>
                    ))}
                  </Select>
                )}
              </Field>
              {rows.length > 1 && (
                <Button
                  size="sm"
                  variant="ghost"
                  className={styles.remove}
                  aria-label={`Remove assumption ${n + 1}`}
                  onClick={() => setRows(rows.filter((_, i) => i !== n))}
                >
                  Remove
                </Button>
              )}
            </fieldset>
          ))}
          <div className={styles.actions}>
            <Button type="submit" variant="primary" disabled={!items}>
              Compare
            </Button>
            <Button variant="secondary" disabled={rows.length >= 30} onClick={() => setRows([...rows, newRow(rows[rows.length - 1].date)])}>
              Add another
            </Button>
            <EditOnly><Button variant="secondary" disabled={h.busy || !items || !name.trim()} onClick={() => void save()}>
              Save
            </Button></EditOnly>
            <Button variant="ghost" onClick={onDone}>
              Close
            </Button>
          </div>
        </form>
      </Card>
      {h.error && (
        <p role="alert" className={styles.error}>
          {h.error}
        </p>
      )}
      {shown && <Result items={shown} />}
      {shown && oneOffs.length > 0 && (
        <Card title="Going ahead?">
          <p className={styles.muted}>
            Nothing above has changed your budget. You can add a one-off cost to Upcoming bills so the forecast counts it.
          </p>
          <ul className={styles.list}>
            {oneOffs.map((i) => (
              <li key={i.name + i.date} className={styles.row}>
                <span className={styles.stack}>
                  <span>{i.name}</span>
                  <span className={styles.muted}>
                    {formatCurrency(i.amount)} on {shortDay(i.date)}
                  </span>
                </span>
                <EditOnly><Button size="sm" variant="secondary" disabled={h.busy || planned.includes(i.name)} onClick={() => void plan(i)}>
                  {planned.includes(i.name) ? 'Added' : 'Add to bills'}
                </Button></EditOnly>
              </li>
            ))}
          </ul>
        </Card>
      )}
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
      <div className={styles.toolbar}>
        <p className={styles.muted}>See what a decision does to your cash, emergency fund and goals before you make it.</p>
        <Button variant="primary" onClick={() => setOpen('new')}>
          Try something
        </Button>
      </div>
      {h.error && (
        <p role="alert" className={styles.error}>
          {h.error}
        </p>
      )}
      <ul className={styles.cards} aria-label="Saved scenarios">
        {h.data?.map((s) => (
          <li key={s.id}>
            <Card title={s.name}>
              <ul className={styles.list}>
                {s.items.map((i, n) => (
                  <li key={n} className={styles.row}>
                    <span>{i.name}</span>
                    <span className={styles.amount}>
                      {formatSignedCurrency(i.amount, true)}
                      {i.monthly && <span className={styles.muted}> a month</span>}
                    </span>
                  </li>
                ))}
              </ul>
              <div className={`${styles.actions} ${styles.foot}`}>
                <Button size="sm" variant="secondary" aria-label={`Open ${s.name}`} onClick={() => setOpen(s)}>
                  Open
                </Button>
                <EditOnly><Button
                  size="sm"
                  variant="ghost"
                  disabled={h.busy}
                  aria-label={`Delete ${s.name}`}
                  onClick={() => void h.run(() => apiClient.delete(`planning/scenarios/${s.id}`))}
                >
                  Delete
                </Button></EditOnly>
              </div>
            </Card>
          </li>
        ))}
      </ul>
      {h.data?.length === 0 && <p className={styles.muted}>Nothing saved yet. Try a big purchase, a new EMI or a change in income.</p>}
    </>
  );
}

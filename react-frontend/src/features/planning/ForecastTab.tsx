import { EditOnly } from '../sharing/EditOnly';
import { useState } from 'react';
import { Button, Field, Input, Segmented, Select } from '@/components/common';
import { Card } from '@/components/common/Card/Card';
import { apiClient } from '@/utils/api';
import { addDays, getTodaysDate } from '@/utils/date.utils';
import { formatCurrency, formatSignedCurrency } from '@/utils/format';
import { shortDay } from '../owed/shortDay';
import { Stat } from '../reports/components/ReportParts';
import { BalanceChart } from './BalanceChart';
import {
  ALL,
  RANGES,
  balancesOf,
  firstAccount,
  idleText,
  itemNote,
  itemsOf,
  type AccountForecast,
  type Forecast,
  type PlanItem,
  type Range,
} from './forecast';
import { MonthsAhead } from './MonthsAhead';
import { useResource } from './useResource';
import styles from './Plan.module.css';

const money = (v: string) => /^\d+(\.\d{1,2})?$/.test(v);

export function ItemRow({ item, onRemove }: { item: PlanItem; onRemove?: () => void }) {
  const note = itemNote(item);
  return (
    <li className={styles.row}>
      <span className={styles.stack}>
        <span>{item.name}</span>
        <span className={styles.muted}>
          {shortDay(item.date)}
          {note && ` · ${note}`}
        </span>
      </span>
      <span className={styles.end}>
        <span className={styles.amount}>{formatSignedCurrency(item.amount, true)}</span>
        {onRemove && item.billId && (
          <EditOnly><Button size="sm" variant="ghost" aria-label={`Remove ${item.name}`} onClick={onRemove}>
            Remove
          </Button></EditOnly>
        )}
      </span>
    </li>
  );
}

function Warning({ account }: { account: AccountForecast }) {
  const short = account.short!;
  const [open, setOpen] = useState(false);
  return (
    <li>
      <div className={styles.row}>
        <span className={styles.headline}>
          {account.name} {short.date === getTodaysDate() ? 'is short now' : `runs short on ${shortDay(short.date)}`}
        </span>
        <span className={`${styles.headline} ${styles.bad}`}>{formatSignedCurrency(short.balance)}</span>
      </div>
      <p className={styles.muted}>
        It needs {formatCurrency(short.amount)} more to stay {account.minimum > 0 ? `above ${formatCurrency(account.minimum)}` : 'above zero'}
        {short.nextIncome ? ` until money arrives on ${shortDay(short.nextIncome)}.` : '. No money is expected into it after that.'}{' '}
        {short.transfer
          ? `Moving ${formatCurrency(short.transfer.amount)} from ${short.transfer.from} by ${shortDay(short.transfer.by)} would cover it.`
          : 'No other account can cover all of it and stay above its own minimum.'}
      </p>
      {short.items.length > 0 && (
        <div>
          <Button variant="link" aria-expanded={open} onClick={() => setOpen(!open)}>
            {open ? 'Hide payments' : 'What takes it there'}
          </Button>
        </div>
      )}
      {open && (
        <div className={styles.detail}>
          <ul>
            {short.items.map((i, n) => (
              <ItemRow key={n} item={i} />
            ))}
          </ul>
        </div>
      )}
    </li>
  );
}

function Minimum({ account, busy, onSave }: { account: AccountForecast; busy: boolean; onSave: (amount: number) => Promise<boolean> }) {
  const [value, setValue] = useState<string>();
  if (value === undefined)
    return (
      <Button size="sm" variant="secondary" onClick={() => setValue(account.minimum ? String(account.minimum) : '')}>
        {account.minimum > 0 ? `Keeps ${formatCurrency(account.minimum)}` : 'Set a minimum'}
      </Button>
    );
  return (
    <form
      className={styles.actions}
      onSubmit={(e) => {
        e.preventDefault();
        if (!value || money(value)) void onSave(Number(value)).then((ok) => ok && setValue(undefined));
      }}
    >
      <Input
        size="sm"
        className={styles.minimum}
        autoFocus
        inputMode="decimal"
        aria-label={`Minimum balance of ${account.name}`}
        placeholder="₹ to keep"
        value={value}
        onChange={(e) => setValue(e.target.value)}
      />
      <Button type="submit" size="sm" variant="primary" disabled={busy || (!!value && !money(value))}>
        Save
      </Button>
    </form>
  );
}

function PlanPayment({ f, busy, onSave, onCancel }: { f: Forecast; busy: boolean; onSave: (b: unknown) => Promise<boolean>; onCancel: () => void }) {
  const [party, setParty] = useState('');
  const [amount, setAmount] = useState('');
  const [dueDate, setDueDate] = useState('');
  const [accountId, setAccountId] = useState(f.accounts[0]?.id ?? '');
  const valid = party.trim() && money(amount) && Number(amount) > 0 && dueDate >= getTodaysDate();
  return (
    <form
      className={styles.form}
      onSubmit={(e) => {
        e.preventDefault();
        if (valid) void onSave({ party: party.trim(), amount: Number(amount), dueDate, accountId }).then((ok) => ok && onCancel());
      }}
    >
      <Field label="What for">{(id) => <Input id={id} maxLength={100} value={party} onChange={(e) => setParty(e.target.value)} />}</Field>
      <Field label="Amount ₹">{(id) => <Input id={id} inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} />}</Field>
      <Field label="When">{(id) => <Input id={id} type="date" min={getTodaysDate()} value={dueDate} onChange={(e) => setDueDate(e.target.value)} />}</Field>
      <Field label="Paid from">
        {(id) => (
          <Select id={id} value={accountId} onChange={(e) => setAccountId(e.target.value)}>
            {f.accounts.map((a) => (
              <option key={a.id} value={a.id}>
                {a.name}
              </option>
            ))}
          </Select>
        )}
      </Field>
      <div className={styles.actions}>
        <Button type="submit" variant="primary" disabled={busy || !valid}>
          Add
        </Button>
        <Button variant="ghost" onClick={onCancel}>
          Cancel
        </Button>
      </div>
    </form>
  );
}

/** Where balances are heading, from what is already known to be due. */
export function ForecastTab() {
  const [range, setRange] = useState<Range>('30');
  const [everyday, setEveryday] = useState(false);
  const [chosen, setChosen] = useState('');
  const [adding, setAdding] = useState(false);
  const h = useResource<Forecast>(`planning/forecast?days=${range}&everyday=${everyday}`);
  const [last, setLast] = useState<Forecast>();
  if (h.data && h.data !== last) setLast(h.data);
  const f = h.data ?? last;
  if (!f) return <p className={styles.muted}>{h.error || 'Loading…'}</p>;
  if (!f.accounts.length) return <p className={styles.muted}>Add a checking or savings account to see where its balance is heading.</p>;
  const account = chosen || firstAccount(f);
  const picked = f.accounts.find((a) => a.id === account);
  const short = f.accounts.filter((a) => a.short);
  const items = itemsOf(f, account);
  const balances = balancesOf(f, account);
  const lowest = Math.min(...balances);
  const moved = (sign: number) => items.reduce((sum, i) => (i.amount * sign > 0 ? sum + Math.abs(i.amount) : sum), 0);
  return (
    <>
      <div className={styles.toolbar}>
        <Segmented label="How far ahead" options={RANGES} value={range} onChange={setRange} />
        <Select size="sm" aria-label="Account" value={account} onChange={(e) => setChosen(e.target.value)}>
          <option value={ALL}>All accounts together</option>
          {f.accounts.map((a) => (
            <option key={a.id} value={a.id}>
              {a.name}
            </option>
          ))}
        </Select>
      </div>
      {h.error && (
        <p role="alert" className={styles.error}>
          {h.error}
        </p>
      )}
      {short.length > 0 && (
        <section className={styles.alert} aria-label="Accounts that run short">
          <ul className={styles.list}>
            {short.map((a) => (
              <Warning key={a.id} account={a} />
            ))}
          </ul>
        </section>
      )}
      <div className={styles.stats}>
        <Stat label="Now" value={balances[0] ?? 0} detail={picked?.name ?? 'All accounts together'} />
        <Stat label="At its lowest" value={lowest} detail={`On ${shortDay(addDays(f.from, balances.indexOf(lowest)))}`} />
        <Stat label="Coming in" value={moved(1)} detail={`Next ${range} days`} />
        <Stat label="Going out" value={moved(-1)} detail={`Next ${range} days, known so far`} />
      </div>
      <Card title="Balance ahead">
        <BalanceChart from={f.from} balances={balances} minimum={picked?.minimum} items={items} />
        {f.everydayPerDay > 0 && (
          <label className={styles.check}>
            <input type="checkbox" checked={everyday} onChange={(e) => setEveryday(e.target.checked)} />
            Allow for usual day-to-day spending, about {formatCurrency(f.everydayPerDay)} a day
          </label>
        )}
        {f.notes.length > 0 && (
          <div>
            {f.notes.map((n) => (
              <p key={n} className={styles.muted}>
                {n}
              </p>
            ))}
          </div>
        )}
      </Card>
      <div className={styles.columns}>
        <Card
          title="Expected"
          actions={
            !adding && (
              <EditOnly><Button size="sm" variant="secondary" onClick={() => setAdding(true)}>
                Add a one-off payment
              </Button></EditOnly>
            )
          }
        >
          {adding && <PlanPayment f={f} busy={h.busy} onSave={(b) => h.run(() => apiClient.post('bills', b))} onCancel={() => setAdding(false)} />}
          {items.length > 0 && (
            <ul className={styles.list}>
              {items.map((i, n) => (
                <ItemRow
                  key={n}
                  item={i}
                  onRemove={() =>
                    void h.run(() => apiClient.put(`bills/${i.billId}`, { party: i.name, amount: -i.amount, dueDate: i.date, closed: 'dismissed' }))
                  }
                />
              ))}
            </ul>
          )}
          {!items.length && <p className={styles.muted}>Nothing is expected in this time.</p>}
        </Card>
        <Card title="Accounts">
          <ul className={styles.list}>
            {f.accounts.map((a) => (
              <li key={a.id} className={styles.row}>
                <span className={styles.stack}>
                  <span>{a.name}</span>
                  <span className={styles.muted}>
                    {formatSignedCurrency(a.balance)} now, {formatSignedCurrency(a.lowest)} at its lowest
                  </span>
                </span>
                <EditOnly><Minimum account={a} busy={h.busy} onSave={(amount) => h.run(() => apiClient.put(`planning/minimums/${a.id}`, { amount }))} /></EditOnly>
              </li>
            ))}
          </ul>
          <p className={styles.muted}>{idleText(f, range, formatCurrency)}</p>
        </Card>
      </div>
      <MonthsAhead />
    </>
  );
}

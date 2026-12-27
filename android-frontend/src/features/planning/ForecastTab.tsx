import { EditOnly } from '../sharing/EditOnly';
import { useState } from 'react';
import { View } from 'react-native';
import { AppText } from '../../components/AppText';
import { Button } from '../../components/Button';
import { Card } from '../../components/Card';
import { LineChart, Segmented, Stat } from '../../components/charts';
import { DateField } from '../../features/loans/screens/DateField';
import { ChoiceChips, ErrorNote, PillButton, SwitchRow, TextField } from '../../components/Form';
import { colors } from '../../theme';
import { apiClient } from '../../utils/api';
import { addDays, formatCurrency, formatDayMonth, todayKey } from '../../utils/date';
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
  type Range
} from './forecast';
import { MonthsAhead } from './MonthsAhead';
import { planStyles as styles } from './planStyles';
import { useResource } from './useResource';

const money = (v: string) => /^\d+(\.\d{1,2})?$/.test(v);

export function ItemRow({ item, onRemove }: { item: PlanItem; onRemove?: () => void }) {
  const note = itemNote(item);
  return (
    <View style={styles.row}>
      <View style={styles.grow}>
        <AppText>{item.name}</AppText>
        <AppText variant="caption" muted>
          {formatDayMonth(item.date)}
          {note ? ` · ${note}` : ''}
        </AppText>
      </View>
      <AppText tabular>{formatCurrency(item.amount, { signed: true })}</AppText>
      {onRemove && item.billId ? <EditOnly><PillButton label="Remove" onPress={onRemove} /></EditOnly> : null}
    </View>
  );
}

function Warning({ account }: { account: AccountForecast }) {
  const short = account.short!;
  const [open, setOpen] = useState(false);
  return (
    <View style={styles.line}>
      <View style={styles.row}>
        <AppText style={styles.grow}>
          {account.name} {short.date === todayKey() ? 'is short now' : `runs short on ${formatDayMonth(short.date)}`}
        </AppText>
        <AppText tone="danger" tabular>
          {formatCurrency(short.balance)}
        </AppText>
      </View>
      <AppText variant="caption" muted>
        It needs {formatCurrency(short.amount)} more to stay above {account.minimum > 0 ? formatCurrency(account.minimum) : 'zero'}
        {short.nextIncome ? ` until money arrives on ${formatDayMonth(short.nextIncome)}.` : '. No money is expected into it after that.'}{' '}
        {short.transfer
          ? `Moving ${formatCurrency(short.transfer.amount)} from ${short.transfer.from} by ${formatDayMonth(short.transfer.by)} would cover it.`
          : 'No other account can cover all of it and stay above its own minimum.'}
      </AppText>
      {short.items.length ? (
        <Button size="sm" variant="ghost" onPress={() => setOpen(!open)}>
          {open ? 'Hide payments' : 'What takes it there'}
        </Button>
      ) : null}
      {open ? (
        <View style={styles.detail}>
          {short.items.map((i, n) => (
            <ItemRow key={n} item={i} />
          ))}
        </View>
      ) : null}
    </View>
  );
}

function AccountRow({ account, busy, onSave }: { account: AccountForecast; busy: boolean; onSave: (amount: number) => Promise<boolean> }) {
  const [value, setValue] = useState<string>();
  return (
    <View style={styles.line}>
      <View style={styles.row}>
        <View style={styles.grow}>
          <AppText>{account.name}</AppText>
          <AppText variant="caption" muted tabular>
            {formatCurrency(account.balance)} now, {formatCurrency(account.lowest)} at its lowest
          </AppText>
        </View>
        {value === undefined ? (
          <EditOnly><PillButton
            label={account.minimum > 0 ? `Keeps ${formatCurrency(account.minimum)}` : 'Set a minimum'}
            onPress={() => setValue(account.minimum ? String(account.minimum) : '')}
          /></EditOnly>
        ) : null}
      </View>
      {value === undefined ? null : (
        <View style={styles.row}>
          <View style={styles.grow}>
            <TextField
              accessibilityLabel={`Minimum balance of ${account.name}`}
              placeholder="₹ to keep"
              keyboardType="decimal-pad"
              value={value}
              onChangeText={setValue}
            />
          </View>
          <Button
            size="sm"
            disabled={busy || (!!value && !money(value))}
            onPress={() => void onSave(Number(value)).then((ok) => ok && setValue(undefined))}
          >
            Save
          </Button>
        </View>
      )}
    </View>
  );
}

function PlanPayment({ f, busy, onSave, onCancel }: { f: Forecast; busy: boolean; onSave: (b: unknown) => Promise<boolean>; onCancel: () => void }) {
  const [party, setParty] = useState('');
  const [amount, setAmount] = useState('');
  const [dueDate, setDueDate] = useState(todayKey());
  const [accountId, setAccountId] = useState(f.accounts[0]?.id ?? '');
  const valid = party.trim() && money(amount) && Number(amount) > 0 && dueDate >= todayKey();
  return (
    <View style={styles.block}>
      <TextField label="What for" maxLength={100} value={party} onChangeText={setParty} />
      <TextField label="Amount ₹" keyboardType="decimal-pad" value={amount} onChangeText={setAmount} />
      <DateField label="When" value={dueDate} onChange={setDueDate} />
      <AppText variant="caption" muted>
        Paid from
      </AppText>
      <ChoiceChips options={f.accounts.map((a) => ({ value: a.id, label: a.name }))} value={accountId} onChange={setAccountId} />
      <View style={styles.row}>
        <Button
          size="sm"
          disabled={busy || !valid}
          onPress={() => void onSave({ party: party.trim(), amount: Number(amount), dueDate, accountId }).then((ok) => ok && onCancel())}
        >
          Add
        </Button>
        <Button size="sm" variant="ghost" onPress={onCancel}>
          Cancel
        </Button>
      </View>
    </View>
  );
}

/** Where balances are heading, from what is already known to be due. */
export function ForecastTab() {
  const [range, setRange] = useState<Range>('30');
  const [everyday, setEveryday] = useState(false);
  const [chosen, setChosen] = useState('');
  const [adding, setAdding] = useState(false);
  const [day, setDay] = useState<number | null>(null);
  const h = useResource<Forecast>(`planning/forecast?days=${range}&everyday=${everyday}`);
  const [last, setLast] = useState<Forecast>();
  if (h.data && h.data !== last) setLast(h.data);
  const f = h.data ?? last;
  if (!f) return h.error ? <ErrorNote>{h.error}</ErrorNote> : <AppText muted>Loading…</AppText>;
  if (!f.accounts.length) return <AppText muted>Add a checking or savings account to see where its balance is heading.</AppText>;
  const account = chosen || firstAccount(f);
  const picked = f.accounts.find((a) => a.id === account);
  const short = f.accounts.filter((a) => a.short);
  const items = itemsOf(f, account);
  const balances = balancesOf(f, account);
  const lowest = Math.min(...balances);
  const moved = (sign: number) => items.reduce((sum, i) => (i.amount * sign > 0 ? sum + Math.abs(i.amount) : sum), 0);
  const date = day === null || day >= balances.length ? null : addDays(f.from, day);
  return (
    <>
      <Segmented options={RANGES} value={range} onChange={setRange} />
      <ChoiceChips
        options={[{ value: ALL, label: 'All accounts' }, ...f.accounts.map((a) => ({ value: a.id, label: a.name }))]}
        value={account}
        onChange={setChosen}
      />
      {h.error ? <ErrorNote>{h.error}</ErrorNote> : null}
      {short.length ? (
        <Card style={styles.block}>
          {short.map((a) => (
            <Warning key={a.id} account={a} />
          ))}
        </Card>
      ) : null}
      <View style={styles.stats}>
        <Stat label="Now" value={formatCurrency(balances[0] ?? 0)} />
        <Stat label="At its lowest" value={formatCurrency(lowest)} detail={`On ${formatDayMonth(addDays(f.from, balances.indexOf(lowest)))}`} />
        <Stat label="Coming in" value={formatCurrency(moved(1))} detail={`Next ${range} days`} />
        <Stat label="Going out" value={formatCurrency(moved(-1))} detail="Known so far" />
      </View>
      <Card style={styles.block}>
        <AppText variant="heading">{picked?.name ?? 'All accounts'}</AppText>
        <AppText variant="caption" muted tabular>
          {date
            ? `${formatDayMonth(date)} · ${formatCurrency(balances[day!])}`
            : 'Tap the chart to see a day'}
        </AppText>
        <LineChart
          points={balances.map((balance, i) => {
            const key = addDays(f.from, i);
            return { key, label: formatDayMonth(key), values: { balance } };
          })}
          series={[{ key: 'balance', label: 'Balance', color: colors.primary }]}
          selected={day}
          onSelect={setDay}
        />
        {f.everydayPerDay > 0 ? (
          <SwitchRow
            title="Allow for day-to-day spending"
            detail={`About ${formatCurrency(f.everydayPerDay)} a day`}
            value={everyday}
            onChange={setEveryday}
          />
        ) : null}
        {f.notes.map((n) => (
          <AppText key={n} variant="caption" muted>
            {n}
          </AppText>
        ))}
      </Card>
      <Card style={styles.block}>
        <AppText variant="heading">Expected</AppText>
        {items.map((i, n) => (
          <ItemRow
            key={n}
            item={i}
            onRemove={() =>
              void h.run(() => apiClient.put(`bills/${i.billId}`, { party: i.name, amount: -i.amount, dueDate: i.date, closed: 'dismissed' }))
            }
          />
        ))}
        {items.length ? null : <AppText muted>Nothing is expected in this time.</AppText>}
        {adding ? (
          <PlanPayment f={f} busy={h.busy} onSave={(b) => h.run(() => apiClient.post('bills', b))} onCancel={() => setAdding(false)} />
        ) : (
          <EditOnly><Button size="sm" variant="secondary" onPress={() => setAdding(true)}>
            Add a one-off payment
          </Button></EditOnly>
        )}
      </Card>
      <Card style={styles.block}>
        <AppText variant="heading">Accounts</AppText>
        {f.accounts.map((a) => (
          <AccountRow key={a.id} account={a} busy={h.busy} onSave={(amount) => h.run(() => apiClient.put(`planning/minimums/${a.id}`, { amount }))} />
        ))}
        <AppText variant="caption" muted>
          {idleText(f, range, formatCurrency)}
        </AppText>
      </Card>
      <MonthsAhead />
    </>
  );
}

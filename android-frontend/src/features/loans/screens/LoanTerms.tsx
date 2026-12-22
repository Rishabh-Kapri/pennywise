import { useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { PillButton, TextField } from '../../../components/Form';
import { spacing } from '../../../theme';
import { formatCurrency } from '../../../utils/date';
import { isDay, isMoney, isRate, today, type LoanLinks, type LoanTerm } from '../useLoanLinks';
import { DateField } from './DateField';

/** Rate and EMI from the loan's first day. */
export function LoanTerms({ links: l, onEditStart }: { links: LoanLinks; onEditStart: () => void }) {
  const [draft, setDraft] = useState<{ date: string; rate: string; amount: string; existing: boolean }>();
  if (!l.ready)
    return l.error ? (
      <Button variant="secondary" onPress={l.refresh}>
        Retry loading the loan history
      </Button>
    ) : null;
  const begin = (t?: LoanTerm) =>
    setDraft({
      date: t?.effectiveOn ?? today(),
      rate: String(t?.rate ?? l.current?.rate ?? ''),
      amount: String(t?.amount ?? l.current?.amount ?? ''),
      existing: !!t
    });
  const replaces = !!draft && !draft.existing && l.terms.some((t) => t.effectiveOn === draft.date);
  const valid = !!draft && isDay(draft.date) && draft.date > l.start && isRate(draft.rate) && isMoney(draft.amount);
  const save = async () => {
    if (draft && valid && (await l.saveTerm(draft.date, Number(draft.amount), Number(draft.rate)))) setDraft(undefined);
  };
  return (
    <Card style={styles.card}>
      <AppText variant="heading">Rate and EMI history</AppText>
      {draft ? (
        <View style={styles.card}>
          {draft.existing ? (
            <AppText>From {draft.date}</AppText>
          ) : (
            <DateField label="Effective from" value={draft.date} onChange={(date) => setDraft({ ...draft, date })} />
          )}
          <TextField
            label="Annual rate %"
            keyboardType="decimal-pad"
            value={draft.rate}
            onChangeText={(rate) => setDraft({ ...draft, rate })}
          />
          <TextField
            label="EMI ₹"
            keyboardType="decimal-pad"
            value={draft.amount}
            onChangeText={(amount) => setDraft({ ...draft, amount })}
          />
          <AppText variant="caption" muted>
            {draft.date <= l.start
              ? `Choose a date after the loan started on ${l.start}. Use Edit for the first rate.`
              : replaces
                ? 'This replaces the change already on this date.'
                : 'Earlier months keep their rate. If the lender changed only the rate, leave the EMI as it is.'}
          </AppText>
          <Button disabled={l.busy || !valid} onPress={() => void save()}>
            Save change
          </Button>
          <Button variant="ghost" disabled={l.busy} onPress={() => setDraft(undefined)}>
            Cancel
          </Button>
        </View>
      ) : (
        <Button variant="secondary" onPress={() => begin()}>
          Add a change
        </Button>
      )}
      {l.terms.map((t) => (
        <View key={t.effectiveOn} style={styles.row}>
          <View style={styles.grow}>
            <AppText tabular>
              {t.rate}% · {formatCurrency(t.amount)}
            </AppText>
            <AppText variant="caption" muted>
              From {t.effectiveOn}
              {t.base ? ' · start' : t.effectiveOn > today() ? ' · upcoming' : ''}
            </AppText>
          </View>
          <PillButton label="Edit" disabled={l.busy} onPress={() => (t.base ? onEditStart() : begin(t))} />
          {t.base ? null : (
            <PillButton label="Remove" tone="danger" disabled={l.busy} onPress={() => void l.removeTerm(t.effectiveOn)} />
          )}
        </View>
      ))}
      {l.error ? (
        <Button variant="ghost" onPress={l.refresh}>
          {l.error + ' Refresh'}
        </Button>
      ) : null}
    </Card>
  );
}

/** The lender's outstanding principal next to the calculated one. */
export function LoanBalanceChecks({ links: l }: { links: LoanLinks }) {
  const [date, setDate] = useState('');
  const [amount, setAmount] = useState('');
  if (!l.ready) return null;
  const dated = isDay(date) && date >= l.start && date <= today();
  const save = async () => {
    if (dated && isMoney(amount) && (await l.saveCheck(date, Number(amount)))) {
      setDate('');
      setAmount('');
    }
  };
  return (
    <Card style={styles.card}>
      <AppText variant="heading">Check with your lender</AppText>
      <AppText variant="caption" muted>
        Enter the principal outstanding from a loan statement. This never changes your loan.
      </AppText>
      <DateField label="Statement date" value={date} onChange={setDate} />
      {date && !dated ? (
        <AppText variant="caption" tone="danger">
          Choose a date between {l.start} and today.
        </AppText>
      ) : null}
      <TextField label="Principal ₹" keyboardType="decimal-pad" value={amount} onChangeText={setAmount} />
      <Button variant="secondary" disabled={l.busy || !dated || !isMoney(amount)} onPress={() => void save()}>
        Compare
      </Button>
      {l.checks.map((c) => {
        const gap = c.calculated - c.outstanding;
        return (
          <View key={c.asOf} style={styles.row}>
            <View style={styles.grow}>
              <AppText weight="semibold">
                {Math.abs(gap) < 1
                  ? 'Matches'
                  : `${formatCurrency(Math.abs(gap))} ${gap > 0 ? 'too high' : 'too low'}`}
              </AppText>
              <AppText variant="caption" muted>
                {c.asOf} · Lender {formatCurrency(c.outstanding)} · Pennywise {formatCurrency(c.calculated)}
              </AppText>
            </View>
            <PillButton label="Remove" tone="danger" disabled={l.busy} onPress={() => void l.saveCheck(c.asOf, null)} />
          </View>
        );
      })}
      {l.checks.some((c) => Math.abs(c.calculated - c.outstanding) >= 1) ? (
        <AppText variant="caption" muted>
          A gap usually means a missing rate change or prepayment, or a wrong start date or amount.
        </AppText>
      ) : null}
    </Card>
  );
}

const styles = StyleSheet.create({
  card: { gap: spacing.md },
  row: { flexDirection: 'row', alignItems: 'center', gap: spacing.sm },
  grow: { flex: 1, minWidth: 0, gap: 2 }
});

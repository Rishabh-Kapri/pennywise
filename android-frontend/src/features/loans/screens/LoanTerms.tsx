import { EditOnly } from '../../sharing/EditOnly';
import { useState } from 'react';
import { Alert, StyleSheet, View } from 'react-native';
import { Pencil, Trash2 } from 'lucide-react-native';
import { useAppDispatch } from '../../../app/hooks';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { TextField } from '../../../components/Form';
import { spacing } from '../../../theme';
import { formatCurrency, formatDayMonthYear, formatExactCurrency } from '../../../utils/date';
import { updateLoanMetadata } from '../store/loanSlice';
import {
  checkMatches,
  isDay,
  isMoney,
  isRate,
  otherCycleFits,
  today,
  type LoanLinks,
  type LoanTerm
} from '../useLoanLinks';
import { DateField } from './DateField';
import { IconAction } from './IconAction';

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
            <AppText>From {formatDayMonthYear(draft.date)}</AppText>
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
              ? `Choose a date after the loan started on ${formatDayMonthYear(l.start)}. Use Edit for the first rate.`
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
        <EditOnly><Button variant="secondary" onPress={() => begin()}>
          Add a change
        </Button></EditOnly>
      )}
      {l.terms.map((t) => (
        <View key={t.effectiveOn} style={styles.row}>
          <View style={styles.grow}>
            <AppText>{formatDayMonthYear(t.effectiveOn)}</AppText>
            {t.base || t.effectiveOn > today() ? (
              <AppText variant="caption" muted>
                {t.base ? 'Start of the loan' : 'Upcoming'}
              </AppText>
            ) : null}
          </View>
          <View style={styles.figures}>
            <AppText tabular>{formatExactCurrency(t.amount)}</AppText>
            <AppText variant="caption" muted tabular>
              {t.rate}%
            </AppText>
          </View>
          <EditOnly><IconAction icon={Pencil} label="Edit" disabled={l.busy} onPress={() => (t.base ? onEditStart() : begin(t))} /></EditOnly>
          {t.base ? null : (
            <EditOnly><IconAction icon={Trash2} label="Remove" disabled={l.busy} onPress={() => void l.removeTerm(t.effectiveOn)} /></EditOnly>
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
  const dispatch = useAppDispatch();
  const [switching, setSwitching] = useState(false);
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
  // Loans paid with one debit have the same lender.
  const loans = l.plan?.parts.map((x) => x.accountId) ?? [l.id];
  const switchCycle = async () => {
    setSwitching(true);
    try {
      for (const accountId of loans)
        await dispatch(updateLoanMetadata({ accountId, updates: { interestByMonth: !l.interestByMonth } })).unwrap();
    } catch {
      Alert.alert("Couldn't change how interest is counted", 'Please try again.');
    } finally {
      setSwitching(false);
    }
  };
  return (
    <Card style={styles.card}>
      <AppText variant="heading">Check with your lender</AppText>
      <EditOnly>
      <AppText variant="caption" muted>
        Enter the principal outstanding from a loan statement. This never changes your loan.
      </AppText>
      <DateField label="Statement date" value={date} onChange={setDate} />
      {date && !dated ? (
        <AppText variant="caption" tone="danger">
          Choose a date between {formatDayMonthYear(l.start)} and today.
        </AppText>
      ) : null}
      <TextField label="Principal ₹" keyboardType="decimal-pad" value={amount} onChangeText={setAmount} />
      <Button variant="secondary" disabled={l.busy || !dated || !isMoney(amount)} onPress={() => void save()}>
        Compare
      </Button>
      </EditOnly>
      {l.checks.map((c) => {
        const gap = c.calculated - c.outstanding;
        return (
          <View key={c.asOf} style={styles.row}>
            <View style={styles.grow}>
              <AppText>{formatDayMonthYear(c.asOf)}</AppText>
              <AppText variant="caption" tone={checkMatches(gap) ? 'success' : 'danger'}>
                {checkMatches(gap) ? 'Matches' : `${formatCurrency(Math.abs(gap))} ${gap > 0 ? 'too high' : 'too low'}`}
              </AppText>
            </View>
            <View style={styles.figures}>
              <AppText variant="caption" tabular>
                Lender {formatCurrency(c.outstanding)}
              </AppText>
              <AppText variant="caption" muted tabular>
                Pennywise {formatCurrency(c.calculated)}
              </AppText>
            </View>
            <EditOnly><IconAction icon={Trash2} label="Remove" disabled={l.busy} onPress={() => void l.saveCheck(c.asOf, null)} /></EditOnly>
          </View>
        );
      })}
      {l.checks.some(otherCycleFits) ? (
        <>
          <AppText>
            {l.interestByMonth
              ? 'Your lender seems to count interest from one EMI date to the next. Counting it that way matches.'
              : 'Your lender seems to charge interest for each calendar month, whatever day the EMI is paid. Counting it that way matches.'}
          </AppText>
          <EditOnly><Button disabled={switching} onPress={() => void switchCycle()}>
            Count it that way
          </Button></EditOnly>
          {loans.length > 1 ? (
            <AppText variant="caption" muted>
              For {loans.map(l.name).join(' and ')}
            </AppText>
          ) : null}
        </>
      ) : l.checks.some((c) => !checkMatches(c.calculated - c.outstanding)) ? (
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
  grow: { flex: 1, minWidth: 0, gap: 2 },
  figures: { alignItems: 'flex-end', gap: 2 }
});

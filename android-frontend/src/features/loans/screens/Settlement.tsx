import { EditOnly } from '../../sharing/EditOnly';
import { useEffect, useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { ChoiceChips, TextField } from '../../../components/Form';
import { spacing } from '../../../theme';
import { formatCurrency, formatDayMonthYear } from '../../../utils/date';
import { isDay, isMoney, today, type LoanLinks, type LoanQuote } from '../useLoanLinks';
import { DateField } from './DateField';

const difference = (calculated: number, lender: number) => {
  const gap = calculated - lender;
  return Math.abs(gap) < 1
    ? 'This matches Pennywise.'
    : `Pennywise had ${formatCurrency(calculated)}, ${formatCurrency(Math.abs(gap))} ${gap > 0 ? 'more' : 'less'} than your lender.`;
};

/** Closes a loan on the lender's figures. */
export function SettleLoan({ links: l, onSettled }: { links: LoanLinks; onSettled: () => void }) {
  const [open, setOpen] = useState(false);
  const [date, setDate] = useState(today);
  const [principal, setPrincipal] = useState('');
  const [interest, setInterest] = useState('');
  const [charges, setCharges] = useState('');
  const [reference, setReference] = useState('');
  const [payment, setPayment] = useState('');
  const [quote, setQuote] = useState<LoanQuote | null>();
  const load = l.quote;
  const dated = isDay(date) && date >= l.start && date <= today();
  useEffect(() => {
    if (!open || !dated) return;
    let live = true;
    load(l.id, date)
      .then((q) => {
        if (live) setQuote(q);
      })
      .catch(() => {
        if (live) setQuote(null);
      });
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- load is a new function each render
  }, [open, dated, date, l.id]);
  if (!l.ready) return null;
  const optional = (v: string) => v === '' || isMoney(v);
  const valid = dated && isMoney(principal) && optional(interest) && optional(charges);
  const total = Number(principal) + Number(interest) + Number(charges);
  // The final payment is one of the last few before the settlement.
  const payments = l.prepayable.filter((p) => !p.review && p.date <= date).slice(0, 4);
  const save = async () => {
    const saved = await l.settle({
      settledOn: date,
      principal: Number(principal),
      interest: Number(interest),
      charges: Number(charges),
      reference,
      ...(payment ? { paymentId: payment } : {})
    });
    if (saved) onSettled();
  };
  return (
    <Card style={styles.card}>
      <AppText variant="heading">Settle this loan</AppText>
      <AppText variant="caption" muted>
        Close the loan once your lender confirms it's paid off. Its history stays, and you can reopen it.
      </AppText>
      {open ? (
        <>
          <DateField label="Settled on" value={date} onChange={setDate} />
          <TextField label="Principal ₹" keyboardType="decimal-pad" value={principal} onChangeText={setPrincipal} />
          <TextField label="Interest ₹" keyboardType="decimal-pad" value={interest} onChangeText={setInterest} />
          <TextField label="Charges ₹" keyboardType="decimal-pad" value={charges} onChangeText={setCharges} />
          <TextField label="Lender reference" maxLength={100} value={reference} onChangeText={setReference} />
          {payments.length ? (
            <>
              <AppText variant="caption" muted>
                Final payment
              </AppText>
              <ChoiceChips
                options={[
                  { value: '', label: 'None' },
                  ...payments.map((p) => ({ value: p.id, label: `${formatDayMonthYear(p.date)} · ${formatCurrency(p.amount)}` }))
                ]}
                value={payment}
                onChange={setPayment}
              />
            </>
          ) : null}
          <AppText variant="caption" muted>
            {!dated
              ? 'Choose a date between the start of the loan and today.'
              : !valid
                ? "Enter the principal from your lender's closing statement. Interest and charges are optional."
                : `Total ${formatCurrency(total)}. ${quote ? difference(quote.balance, Number(principal)) + ' ' : ''}The balance becomes zero${l.plan ? ' and the combined EMI ends' : ''}.`}
          </AppText>
          {l.error ? <AppText tone="danger">{l.error}</AppText> : null}
          <Button disabled={l.busy || !valid} onPress={() => void save()}>
            Settle loan
          </Button>
          <Button variant="ghost" disabled={l.busy} onPress={() => setOpen(false)}>
            Cancel
          </Button>
        </>
      ) : (
        <EditOnly><Button variant="secondary" onPress={() => setOpen(true)}>
          Settle
        </Button></EditOnly>
      )}
    </Card>
  );
}

export function SettlementDetails({ links: l, onReopened }: { links: LoanLinks; onReopened: () => void }) {
  const s = l.settlement;
  if (!l.ready) return null;
  const reopen = async () => {
    if (await l.reopen()) onReopened();
  };
  return (
    <Card style={styles.card}>
      <AppText variant="heading">{s ? `Settled on ${formatDayMonthYear(s.settledOn)}` : 'Closed'}</AppText>
      {s ? (
        <>
          {[
            ['Principal', formatCurrency(s.principal)],
            ['Interest', formatCurrency(s.interest)],
            ['Charges', formatCurrency(s.charges)],
            ...(s.reference ? [['Lender reference', s.reference]] : [])
          ].map(([label, value]) => (
            <View key={label} style={styles.row}>
              <AppText muted>{label}</AppText>
              <AppText tabular>{value}</AppText>
            </View>
          ))}
          <AppText variant="caption" muted>
            {difference(s.calculated, s.principal)}
          </AppText>
          <EditOnly><Button variant="secondary" disabled={l.busy} onPress={() => void reopen()}>
            Reopen loan
          </Button></EditOnly>
        </>
      ) : (
        <AppText variant="caption" muted>
          This loan was closed without settlement details. Reopen it from Accounts.
        </AppText>
      )}
      {l.error ? <AppText tone="danger">{l.error}</AppText> : null}
    </Card>
  );
}

const styles = StyleSheet.create({
  card: { gap: spacing.md },
  row: { flexDirection: 'row', justifyContent: 'space-between', gap: spacing.md }
});

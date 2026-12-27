import { EditOnly } from '../../sharing/EditOnly';
import { useEffect, useState } from 'react';
import { View } from 'react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { ChoiceChips, PillButton, TextField } from '../../../components/Form';
import { formatCurrency, formatDayMonthYear } from '../../../utils/date';
import type { LoanLinks } from '../useLoanLinks';
import { isDay, isMoney, lowerEmi, monthsSaved, type LoanPosting, type LoanQuote } from '../loanRules';
import { DateField } from '../../../components/DateField';

/** Extra payments to principal, and whether each shortens the loan or lowers its EMI. */
export function Prepayments({ links: l }: { links: LoanLinks }) {
  const [picking, setPicking] = useState(false);
  if (!l.ready) return null;
  // Combined payments under review are marked where they're reviewed.
  const payments = l.prepayable.filter((p) => !p.review);
  const open = payments.find((p) => p.id === l.prepaying);
  const marked = payments.filter((p) => p.prepaid > 0);
  const suggested = payments.filter((p) => !p.prepaid && p.suggested > 0);
  const unmarked = payments.filter((p) => !p.prepaid);
  const choose = (p: LoanPosting) => {
    setPicking(false);
    l.setPrepaying(p.id);
  };
  return (
    <Card style={layout.gapMd}>
      <AppText variant="heading">Prepayments</AppText>
      <Caption>
        {payments.length
          ? 'A prepayment reduces principal from the day you paid it. Unmarked payments count on the EMI date.'
          : `Record the payment as a transfer to ${l.name(l.id)} first, then mark it here.`}
      </Caption>
      {open ? (
        <EditOnly><PrepaymentForm key={open.id} links={l} payment={open} /></EditOnly>
      ) : (
        <>
          {marked.map((p) => (
            <View key={p.id} style={layout.rowSm}>
              <View style={layout.growTight}>
                <AppText tabular>{formatCurrency(p.prepaid)}</AppText>
                <Caption>
                  {formatDayMonthYear(p.date)} ·{' '}
                  {p.effect === 'emi' && p.emiFrom
                    ? `EMI ${formatCurrency(p.emi ?? 0)} from ${p.emiFrom}`
                    : 'Shorter term'}
                </Caption>
              </View>
              <EditOnly><PillButton label="Edit" disabled={l.busy} onPress={() => choose(p)} /></EditOnly>
              <EditOnly><PillButton label="Unmark" tone="danger" disabled={l.busy} onPress={() => void l.removePrepayment(p)} /></EditOnly>
            </View>
          ))}
          {(picking ? unmarked : suggested).map((p) => (
            <View key={p.id} style={layout.rowSm}>
              <View style={layout.growTight}>
                <AppText tabular>{formatCurrency(p.amount)}</AppText>
                <Caption>
                  {formatDayMonthYear(p.date)}
                  {p.suggested > 0 ? ' · Looks like an extra payment' : ''}
                </Caption>
              </View>
              <EditOnly><PillButton label={p.suggested > 0 ? 'Check' : 'Choose'} onPress={() => choose(p)} /></EditOnly>
            </View>
          ))}
          {unmarked.length > suggested.length ? (
            <EditOnly><Button variant="secondary" onPress={() => setPicking(!picking)}>
              {picking ? 'Show fewer' : 'Mark another payment'}
            </Button></EditOnly>
          ) : null}
        </>
      )}
    </Card>
  );
}

export function PrepaymentForm({ links: l, payment: p }: { links: LoanLinks; payment: LoanPosting }) {
  const [loan, setLoan] = useState(l.id);
  const [amount, setAmount] = useState(String(p.prepaid || p.suggested || p.amount));
  const [effect, setEffect] = useState<'term' | 'emi'>(p.effect || 'term');
  // Unset until edited, so the suggestion follows the amount.
  const [emi, setEmi] = useState(p.emi ? String(p.emi) : undefined);
  const [from, setFrom] = useState(p.emiFrom || undefined);
  const [quote, setQuote] = useState<LoanQuote | null>();
  const load = l.quote;
  useEffect(() => {
    let live = true;
    load(loan, p.date)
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
  }, [loan, p.date]);

  const prepaid = Number(amount);
  const others = p.parts?.reduce((sum, x) => sum + (l.termOn(x.accountId, p.date)?.amount ?? 0), 0) ?? 0;
  // A combined payment is all prepayment, or every loan's EMI plus the extra.
  const splits = !p.review || prepaid === p.amount || Math.round((others + prepaid - p.amount) * 100) === 0;
  const validAmount = isMoney(amount) && prepaid > 0 && prepaid <= p.amount && splits;
  const clears = !!quote && prepaid >= quote.balance;
  const newEmi = emi ?? (quote && validAmount && !clears ? String(lowerEmi(quote, prepaid)) : '');
  const newFrom = from ?? quote?.nextDue ?? '';
  const canLower = isMoney(newEmi) && Number(newEmi) > 0 && isDay(newFrom) && newFrom > p.date;
  const valid = validAmount && (effect === 'term' || canLower);
  const saved = quote && validAmount && !clears ? monthsSaved(quote, prepaid) : 0;
  const save = async () => {
    if (!valid) return;
    const lowered = effect === 'emi' ? { emi: Number(newEmi), from: newFrom } : undefined;
    if (await l.savePrepayment(loan, p, prepaid, lowered)) l.setPrepaying('');
  };
  return (
    <View style={layout.gapMd}>
      <AppText>
        {formatDayMonthYear(p.date)} · {formatCurrency(p.amount)}
      </AppText>
      {p.review && p.parts ? (
        <ChoiceChips
          options={p.parts.map((x) => ({ value: x.accountId, label: l.name(x.accountId) }))}
          value={loan}
          onChange={(k) => {
            if (k === loan) return;
            setQuote(undefined);
            setLoan(k);
          }}
        />
      ) : null}
      <TextField label="Prepaid ₹" keyboardType="decimal-pad" value={amount} onChangeText={setAmount} />
      {!validAmount ? (
        <AppText variant="caption" tone="danger">
          {splits
            ? `Enter an amount up to ${formatCurrency(p.amount)}.`
            : `Enter all ${formatCurrency(p.amount)}${p.amount > others ? `, or ${formatCurrency(p.amount - others)} if it includes this month's EMIs` : ''}. For anything else, split the payment under Combined EMI first.`}
        </AppText>
      ) : prepaid < p.amount ? (
        <>
          <Caption>The other {formatCurrency(p.amount - prepaid)} counts as the EMI.</Caption>
          <Button size="sm" variant="ghost" onPress={() => setAmount(String(p.amount))}>
            Use the full payment
          </Button>
        </>
      ) : null}
      <ChoiceChips
        options={[
          { value: 'term', label: 'Shorter term, same EMI' },
          { value: 'emi', label: 'Lower EMI, same end date' }
        ]}
        value={effect}
        onChange={setEffect}
      />
      {effect === 'emi' ? (
        <>
          <TextField label="New EMI ₹" keyboardType="decimal-pad" value={newEmi} onChangeText={setEmi} />
          <DateField label="New EMI from" value={newFrom} onChange={setFrom} />
          <Caption>
            {clears
              ? 'This clears the loan, so there is no EMI left to lower.'
              : newFrom && newFrom <= p.date
                ? 'The new EMI must start after the prepayment.'
                : quote
                  ? `Was ${formatCurrency(quote.emi)}. The amount is an estimate, so use your lender's figure if you have it.`
                  : quote === null
                    ? "Couldn't suggest an EMI. Enter your lender's figure."
                    : 'Working out the new EMI…'}
          </Caption>
        </>
      ) : saved > 0 ? (
        <Caption>
          About {saved} fewer {saved === 1 ? 'EMI' : 'EMIs'}.
        </Caption>
      ) : null}
      {l.error ? <AppText tone="danger">{l.error}</AppText> : null}
      <Button disabled={l.busy || !valid} onPress={() => void save()}>
        Save prepayment
      </Button>
      <Button variant="ghost" disabled={l.busy} onPress={() => l.setPrepaying('')}>
        Cancel
      </Button>
    </View>
  );
}

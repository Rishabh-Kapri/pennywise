import { useState } from 'react';
import { View } from 'react-native';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { ErrorNote, PillButton, SwitchRow, TextField } from '../../../components/Form';
import { spacing } from '../../../theme';
import { formatDayMonth, formatDayMonthYear, formatExactCurrency } from '../../../utils/date';
import { changeShare, reviewReason, splitOf, type LoanDecision, type LoanLinks, type LoanReview } from '../useLoanLinks';
import { PrepaymentForm } from './Prepayments';

const keyOf = (r: LoanReview) => r.payments[0].id;
const count = (n: number) => `${n} ${n === 1 ? 'payment' : 'payments'}`;

/** Combined payments that match no EMI total. Payments of one amount share one answer. */
export function LoanReviews({ links: l }: { links: LoanLinks }) {
  const [edited, setEdited] = useState<Record<string, Record<string, string>>>({});
  const [kept, setKept] = useState<Record<string, boolean>>({});
  const [listed, setListed] = useState('');
  const extra = l.prepayable.find((p) => p.review && p.id === l.prepaying);
  if (extra)
    return (
      <Card style={{ gap: spacing.md }}>
        <AppText variant="heading">Mark a prepayment</AppText>
        <PrepaymentForm key={extra.id} links={l} payment={extra} />
      </Card>
    );
  if (!l.reviews.length) return null;
  const sharesOf = (r: LoanReview) =>
    edited[keyOf(r)] ?? Object.fromEntries(r.parts.map((x) => [x.accountId, String(x.amount)]));
  const continues = (r: LoanReview) => r.canContinue && (kept[keyOf(r)] ?? r.payments.length > 1);
  const decide = (r: LoanReview): LoanDecision | undefined => {
    const parts = splitOf(r, sharesOf(r));
    return parts && { sourceId: r.sourceId, parts, payments: r.payments, continue: continues(r) };
  };
  const decisions = l.reviews.map(decide);
  const total = l.reviews.reduce((sum, r) => sum + r.payments.length, 0);
  const save = (chosen: (LoanDecision | undefined)[]) => {
    const ready = chosen.filter((d) => d !== undefined);
    if (ready.length === chosen.length) void l.confirmReviews(ready);
  };
  return (
    <Card style={{ gap: spacing.lg }}>
      <View style={{ gap: spacing.xs }}>
        <AppText variant="heading">Payments to check</AppText>
        <AppText variant="caption" muted>
          {count(total)} {total === 1 ? "isn't" : "aren't"} counted in your loan balances until you confirm the split.
        </AppText>
      </View>
      {l.reviews.map((r, i) => {
        const key = keyOf(r);
        const shares = sharesOf(r);
        const first = r.payments[0].date;
        const last = r.payments[r.payments.length - 1].date;
        const many = r.payments.length > 1;
        return (
          <View key={key} style={{ gap: spacing.md }}>
            <View>
              <AppText variant="heading" tabular>
                {formatExactCurrency(r.total)}
              </AppText>
              <AppText>
                {many
                  ? `${count(r.payments.length)}, ${(first.slice(0, 4) === last.slice(0, 4) ? formatDayMonth : formatDayMonthYear)(first)} to ${formatDayMonthYear(last)}`
                  : formatDayMonthYear(first)}
              </AppText>
              <AppText variant="caption" muted>
                {reviewReason(r)}
              </AppText>
            </View>
            {r.parts.map((x) => (
              <TextField
                key={x.accountId}
                label={`${l.name(x.accountId)} ₹`}
                keyboardType="decimal-pad"
                value={shares[x.accountId]}
                onChangeText={(v) => setEdited({ ...edited, [key]: changeShare(r, shares, x.accountId, v) })}
              />
            ))}
            {decisions[i] ? null : (
              <AppText variant="caption" tone="danger">
                The shares must add up to {formatExactCurrency(r.total)}.
              </AppText>
            )}
            {r.canContinue ? (
              <SwitchRow
                title={`Use as the EMIs from ${formatDayMonthYear(first)}`}
                detail="Later payments won't need checking"
                value={continues(r)}
                onChange={(v) => setKept({ ...kept, [key]: v })}
              />
            ) : null}
            <Button
              size="sm"
              variant={l.reviews.length > 1 ? 'secondary' : 'primary'}
              disabled={l.busy || !decisions[i]}
              onPress={() => save([decisions[i]])}
            >
              {many ? `Confirm ${r.payments.length}` : 'Confirm'}
            </Button>
            {!many && r.reason !== 'interest' ? (
              <Button size="sm" variant="ghost" disabled={l.busy} onPress={() => l.setPrepaying(key)}>
                It's a prepayment
              </Button>
            ) : null}
            {many ? (
              <Button size="sm" variant="ghost" onPress={() => setListed(listed === key ? '' : key)}>
                {listed === key ? 'Hide dates' : 'One of these is different'}
              </Button>
            ) : null}
            {many && listed === key ? (
              <View style={{ gap: spacing.sm }}>
                {r.payments.map((p) => (
                  <View key={p.id} style={{ flexDirection: 'row', alignItems: 'center', justifyContent: 'space-between' }}>
                    <AppText>{formatDayMonthYear(p.date)}</AppText>
                    <PillButton label="It's a prepayment" disabled={l.busy} onPress={() => l.setPrepaying(p.id)} />
                  </View>
                ))}
                <AppText variant="caption" muted>
                  To split one differently, use Adjust under Combined EMI.
                </AppText>
              </View>
            ) : null}
          </View>
        );
      })}
      {l.reviews.length > 1 ? (
        <Button disabled={l.busy || decisions.some((d) => !d)} onPress={() => save(decisions)}>
          {`Confirm all ${total}`}
        </Button>
      ) : null}
      {l.error ? <ErrorNote>{l.error}</ErrorNote> : null}
    </Card>
  );
}

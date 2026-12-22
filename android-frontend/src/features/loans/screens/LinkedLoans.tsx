import { useState } from 'react';
import { View } from 'react-native';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { TextField } from '../../../components/Form';
import { DatePickerOverlay } from '../../../components/DatePicker';
import { formatCurrency } from '../../../utils/date';
import { spacing } from '../../../theme';
import type { useLoanLinks } from '../useLoanLinks';

export function LinkedLoans({ links: l }: { links: ReturnType<typeof useLoanLinks> }) {
  const [picker, setPicker] = useState(false);
  const [expanded, setExpanded] = useState(false);
  if (!l.ready)
    return l.error ? (
      <Button variant="secondary" onPress={l.refresh}>
        Retry loading loan links
      </Button>
    ) : null;
  const reviews = l.payments.filter((p) => p.review);
  if (!l.plans.length && !l.choices.length)
    return <AppText variant="caption">Add a second loan to split a combined EMI.</AppText>;
  return (
    <Card style={{ gap: spacing.md }}>
      <AppText variant="heading">Combined EMI</AppText>
      <AppText variant="caption">
        Record the full transfer once to {l.name(l.source)}. The split affects principal and interest only.
        {l.plans.length ? ' Editing a loan changes its rate and payment only before the first schedule.' : ''}
      </AppText>
      {reviews.length > 0 ? (
        <AppText tone="danger">{reviews.length} {reviews.length === 1 ? 'payment' : 'payments'} excluded from loan balances until reviewed.</AppText>
      ) : null}
      {l.draft.length ? (
        <View style={{ gap: spacing.md }}>
          {l.payment ? (
            <AppText>
              Split {formatCurrency(l.payment.total)} on {l.date}
            </AppText>
          ) : (
            <Button variant="secondary" onPress={() => setPicker(true)}>
              {'Effective from ' + l.date}
            </Button>
          )}
          {l.draft.map((p, i) => (
            <View key={i} style={{ gap: spacing.sm }}>
              {!l.plans.length && i === 1 ? (
                l.choices.map((k) => (
                  <Button
                    key={k}
                    size="sm"
                    variant={p.accountId === k ? 'primary' : 'secondary'}
                    onPress={() => l.change(i, 'accountId', k)}
                  >
                    {l.name(k)}
                  </Button>
                ))
              ) : (
                <AppText weight="semibold">{l.name(p.accountId)}</AppText>
              )}
              <TextField
                label="Amount ₹"
                keyboardType="decimal-pad"
                value={p.amount}
                onChangeText={(v) => l.change(i, 'amount', v)}
              />
              {!l.payment ? (
                <TextField
                  label="Annual rate %"
                  keyboardType="decimal-pad"
                  value={p.rate}
                  onChangeText={(v) => l.change(i, 'rate', v)}
                />
              ) : null}
            </View>
          ))}
          <AppText>Total {formatCurrency(l.total)}</AppText>
          <AppText variant="caption">
            {l.payment
              ? 'Match this payment exactly. Future amounts stay unchanged.'
              : l.plans.some((p) => p.effectiveOn === l.date)
                ? 'Replaces this schedule. Choose a later date to preserve earlier terms.'
                : 'Choose a date on or after both loans started.'}
          </AppText>
          <Button disabled={!l.valid || l.busy} onPress={() => void l.save()}>
            {l.payment ? 'Save this payment' : 'Save schedule'}
          </Button>
          <Button variant="ghost" disabled={l.busy} onPress={l.cancel}>
            Cancel
          </Button>
          {picker ? (
            <DatePickerOverlay
              value={l.date}
              onSelect={(date) => {
                l.setDate(date);
                setPicker(false);
              }}
              onClose={() => setPicker(false)}
            />
          ) : null}
        </View>
      ) : (
        <>
          <Button variant="secondary" onPress={() => l.begin(l.plans[0])}>
            {l.plans.length ? 'Change terms' : 'Link another loan'}
          </Button>
          {l.plans.length ? (
            <Button variant="ghost" onPress={() => setExpanded(!expanded)}>
              {expanded ? 'Hide history' : 'Schedules and payments'}
            </Button>
          ) : null}
          {expanded
            ? l.plans.map((p) => (
                <View key={p.effectiveOn} style={{ gap: spacing.sm }}>
                  <AppText weight="semibold">From {p.effectiveOn}</AppText>
                  {p.parts.map((x) => (
                    <AppText key={x.accountId}>
                      {l.name(x.accountId)} · {formatCurrency(x.amount)} at {x.rate}%
                    </AppText>
                  ))}
                  <Button size="sm" variant="secondary" onPress={() => l.begin(p)}>
                    Correct schedule
                  </Button>
                </View>
              ))
            : null}
          {(expanded ? l.payments : reviews).map((p) => (
            <View key={p.id} style={{ gap: spacing.sm }}>
              <AppText>
                {p.date} · {formatCurrency(p.total)}
              </AppText>
              {!p.review ? (
                <AppText variant="caption">
                  {p.parts.map((x) => l.name(x.accountId) + ' ' + formatCurrency(x.amount)).join(' · ')}
                </AppText>
              ) : null}
              <Button size="sm" variant="secondary" onPress={() => l.begin(undefined, p)}>
                {p.review ? 'Review payment' : 'Adjust payment'}
              </Button>
            </View>
          ))}
        </>
      )}
      {l.error ? (
        <Button variant="ghost" onPress={l.refresh}>
          {l.error + ' Refresh'}
        </Button>
      ) : null}
    </Card>
  );
}

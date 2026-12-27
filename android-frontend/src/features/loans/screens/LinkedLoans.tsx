import { EditOnly } from '../../sharing/EditOnly';
import { useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { Pencil } from 'lucide-react-native';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { ChoiceChips, TextField } from '../../../components/Form';
import { colors, spacing } from '../../../theme';
import { formatCurrency, formatDayMonthYear, formatExactCurrency } from '../../../utils/date';
import { changeShare, isDay, isMoney, today, type LoanLinks, type LoanPaymentEntry } from '../useLoanLinks';
import { DateField } from './DateField';
import { IconAction } from './IconAction';

/** Loans that share one bank payment. Each loan's share is its own EMI on that date. */
export function LinkedLoans({ links: l }: { links: LoanLinks }) {
  const [draft, setDraft] = useState<{ ids: string[]; date: string }>();
  const [ending, setEnding] = useState<string>();
  const [entry, setEntry] = useState<LoanPaymentEntry>();
  const [amounts, setAmounts] = useState<Record<string, string>>({});
  const [expanded, setExpanded] = useState(false);
  if (!l.ready || (!l.plan && !l.choices.length && !l.payments.length)) return null;
  const begin = () => {
    const ids = l.plan?.parts.map((p) => p.accountId) ?? [l.id, l.choices[0]];
    setDraft({ ids, date: l.plan?.effectiveOn ?? l.linkableFrom(ids) });
  };
  const share = (k: string) => (draft ? l.termOn(k, draft.date) : undefined);
  const shared = draft?.ids.reduce((sum, k) => sum + (share(k)?.amount ?? 0), 0) ?? 0;
  const canLink = !!draft && isDay(draft.date) && draft.ids.every(share) && draft.date >= l.linkableFrom(draft.ids);
  const suggested = (id: string) => l.reviews.find((r) => r.payments.some((p) => p.id === id))?.parts;
  const review = (p: LoanPaymentEntry) => {
    setEntry(p);
    setAmounts(
      Object.fromEntries(
        p.parts.map((x) => [x.accountId, String(p.review ? (suggested(p.id)?.find((y) => y.accountId === x.accountId)?.amount ?? 0) : x.amount)])
      )
    );
  };
  const total = Object.values(amounts).reduce((sum, v) => sum + Math.round(Number(v) * 100), 0);
  const canEnd = !!ending && !!l.plan && isDay(ending) && ending >= l.plan.effectiveOn;
  const saveEnd = async () => {
    if (ending && (await l.unlink(ending))) setEnding(undefined);
  };
  const canSplit = !!entry && Object.values(amounts).every(isMoney) && total === Math.round(entry.total * 100);
  const saveLink = async () => {
    if (draft && (await l.link(draft.ids, draft.date))) setDraft(undefined);
  };
  const saveSplit = async () => {
    if (!entry) return;
    const parts = entry.parts.map((x) => ({ accountId: x.accountId, amount: Number(amounts[x.accountId]) }));
    if (await l.allocate(entry, parts)) setEntry(undefined);
  };

  return (
    <Card style={{ gap: spacing.md }}>
      <AppText variant="heading">Combined EMI</AppText>
      <AppText variant="caption" muted>
        {l.plan
          ? `One payment to ${l.name(l.source)} has covered these loans since ${formatDayMonthYear(l.plan.effectiveOn)}.`
          : `If one bank payment covers two loans, link them and record it once to ${l.name(l.id)}.`}
      </AppText>
      {draft
        ? null
        : l.plan?.parts.map((x) => (
            <View key={x.accountId} style={styles.line}>
              <AppText style={styles.grow}>{l.name(x.accountId)}</AppText>
              <AppText tabular>{formatExactCurrency(x.amount)} a month</AppText>
            </View>
          ))}
      {draft ? (
        <View style={{ gap: spacing.md }}>
          {l.plan ? null : (
            <ChoiceChips
              options={l.choices.map((k) => ({ value: k, label: l.name(k) }))}
              value={draft.ids[1]}
              onChange={(k) => setDraft({ ids: [l.id, k], date: l.linkableFrom([l.id, k]) })}
            />
          )}
          <DateField
            label="First combined payment"
            value={draft.date}
            onChange={(date) => setDraft({ ...draft, date })}
          />
          <AppText variant="caption" muted>
            {canLink
              ? `On that date: ${draft.ids.map((k) => `${l.name(k)} ${formatCurrency(share(k)?.amount ?? 0)}`).join(' + ')} = ${formatCurrency(shared)}. Change a share in that loan's rate and EMI history.`
              : `Choose a date on or after ${formatDayMonthYear(l.linkableFrom(draft.ids))}.`}
          </AppText>
          <Button disabled={l.busy || !canLink} onPress={() => void saveLink()}>
            {l.plan ? 'Save date' : 'Link loans'}
          </Button>
          <Button variant="ghost" disabled={l.busy} onPress={() => setDraft(undefined)}>
            Cancel
          </Button>
        </View>
      ) : entry ? (
        <View style={{ gap: spacing.md }}>
          <AppText weight="semibold">
            Split {formatExactCurrency(entry.total)} on {formatDayMonthYear(entry.date)}
          </AppText>
          {entry.parts.map((x) => (
            <TextField
              key={x.accountId}
              label={`${l.name(x.accountId)} ₹`}
              keyboardType="decimal-pad"
              value={amounts[x.accountId] ?? ''}
              onChangeText={(v) => setAmounts(changeShare(entry, amounts, x.accountId, v))}
            />
          ))}
          <AppText variant="caption" muted>
            Total {formatExactCurrency(total / 100)}. It must equal this payment. Other payments stay unchanged.
          </AppText>
          <Button disabled={l.busy || !canSplit} onPress={() => void saveSplit()}>
            Save this payment
          </Button>
          <Button variant="ghost" disabled={l.busy} onPress={() => setEntry(undefined)}>
            Cancel
          </Button>
        </View>
      ) : ending !== undefined ? (
        <View style={{ gap: spacing.md }}>
          <DateField label="Paid separately from" value={ending} onChange={setEnding} />
          <AppText variant="caption" muted>
            Earlier payments keep their split. From this day, a payment to {l.name(l.source)} counts only toward that
            loan. You can link them again later.
          </AppText>
          <Button disabled={l.busy || !canEnd} onPress={() => void saveEnd()}>
            Unlink loans
          </Button>
          <Button variant="ghost" disabled={l.busy} onPress={() => setEnding(undefined)}>
            Cancel
          </Button>
        </View>
      ) : (
        <>
          {l.plan || l.choices.length ? (
            <EditOnly><Button variant="secondary" onPress={begin}>
              {l.plan ? 'Start earlier' : 'Link another loan'}
            </Button></EditOnly>
          ) : null}
          {l.plan ? (
            <EditOnly><Button variant="ghost" onPress={() => setEnding(today())}>
              Stop combining
            </Button></EditOnly>
          ) : null}
          {(expanded ? l.payments : l.payments.slice(0, 4)).map((p) => (
            <View key={p.id} style={styles.payment}>
              <View style={styles.grow}>
                <View style={styles.line}>
                  <AppText style={styles.grow}>{formatDayMonthYear(p.date)}</AppText>
                  <AppText tabular>{formatExactCurrency(p.total)}</AppText>
                </View>
                {p.review ? (
                  <AppText variant="caption" muted>
                    Not split yet
                  </AppText>
                ) : (
                  p.parts.map((x) => (
                    <View key={x.accountId} style={styles.line}>
                      <AppText variant="caption" muted style={styles.grow}>
                        {l.name(x.accountId)}
                      </AppText>
                      <AppText variant="caption" muted tabular>
                        {formatExactCurrency(x.amount)}
                      </AppText>
                    </View>
                  ))
                )}
              </View>
              <EditOnly><IconAction icon={Pencil} label={`Adjust ${formatDayMonthYear(p.date)}`} onPress={() => review(p)} /></EditOnly>
            </View>
          ))}
          {l.payments.length > 4 ? (
            <Button variant="ghost" onPress={() => setExpanded(!expanded)}>
              {expanded ? 'Show fewer' : `Show all ${l.payments.length} payments`}
            </Button>
          ) : null}
        </>
      )}
    </Card>
  );
}

const styles = StyleSheet.create({
  line: { flexDirection: 'row', alignItems: 'center', gap: spacing.md },
  grow: { flex: 1, minWidth: 0, gap: 2 },
  payment: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    paddingTop: spacing.md,
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: colors.border
  }
});

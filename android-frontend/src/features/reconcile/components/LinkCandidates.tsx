import { layout } from '../../../components/layout';
import { useState } from 'react';
import { ActivityIndicator, Alert, Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { Square, SquareCheck } from 'lucide-react-native';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { colors, radii, spacing } from '../../../theme';
import { money, shortDay } from '../statementIdentity';
import { signedAmount, type StatementLedgerTxn, type StatementRow } from '../types';
import { errorText } from '../../../utils/errors';
import { Amount, rowStyles } from './rowParts';

/**
 * The account's transactions not on the statement, oldest first like the
 * statement. Several can be picked: a payment made in parts, or a row that
 * bundles several.
 */
export function LinkCandidates({
  row,
  linked,
  candidates,
  onLink
}: {
  row: StatementRow;
  /** what the row's linked transactions already add up to */
  linked: number;
  candidates: StatementLedgerTxn[];
  onLink: (transactionIds: string[]) => Promise<void>;
}) {
  const [picked, setPicked] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const sorted = [...candidates].sort((a, b) => a.date.slice(0, 10).localeCompare(b.date.slice(0, 10)));
  const cents = (v: number) => Math.round(v * 100) / 100;
  const left = cents(
    signedAmount(row) - linked - candidates.filter((t) => picked.includes(t.id)).reduce((sum, t) => sum + t.amount, 0)
  );

  if (sorted.length === 0) {
    return (
      <AppText muted style={layout.textCenter}>
        Every transaction in this account for the statement's period is already matched.
      </AppText>
    );
  }
  const link = () => {
    setBusy(true);
    onLink(picked).catch((err: unknown) => {
      setBusy(false);
      Alert.alert("Couldn't link them", errorText(err, String(err)));
    });
  };
  return (
    <View style={layout.grow}>
      <ScrollView contentContainerStyle={layout.gapSm} keyboardShouldPersistTaps="handled">
        {sorted.map((t) => {
          const on = picked.includes(t.id);
          const apart = cents(left - t.amount);
          return (
            <Pressable
              key={t.id}
              accessibilityRole="checkbox"
              accessibilityState={{ checked: on }}
              disabled={busy}
              style={({ pressed }) => [styles.candidate, on && styles.candidateOn, pressed && rowStyles.pressed]}
              onPress={() => setPicked((p) => (on ? p.filter((x) => x !== t.id) : [...p, t.id]))}
            >
              {on ? <SquareCheck size={18} color={colors.primary} /> : <Square size={18} color={colors.muted} />}
              <View style={layout.grow}>
                <AppText weight="medium" numberOfLines={1}>
                  {t.payeeName || t.note || 'Transaction'}
                </AppText>
                <Caption numberOfLines={1}>
                  {shortDay(t.date)}
                  {t.categoryName ? ` · ${t.categoryName}` : ''}
                </Caption>
              </View>
              <View style={rowStyles.amountCol}>
                <Amount value={t.amount} />
                {!on && apart !== 0 ? (
                  <AppText variant="caption" tone="faint">
                    {money(Math.abs(apart))} apart
                  </AppText>
                ) : null}
              </View>
            </Pressable>
          );
        })}
      </ScrollView>
      <View style={styles.linkFooter}>
        <Caption style={layout.grow}>
          {picked.length === 0
            ? 'Pick one or more. A different total is fine: you can book the difference after linking.'
            : left === 0
              ? `${picked.length} picked · adds up exactly`
              : `${picked.length} picked · ${money(Math.abs(left))} ${left > 0 ? 'short' : 'over'}`}
        </Caption>
        <Button size="sm" disabled={busy || picked.length === 0} onPress={link}>
          {busy ? <ActivityIndicator color={colors.text} /> : `Link${picked.length > 1 ? ` ${picked.length}` : ''}`}
        </Button>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  candidate: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    padding: spacing.md,
    borderRadius: radii.md,
    borderWidth: 1,
    borderColor: 'transparent',
    backgroundColor: colors.surfaceStrong
  },
  candidateOn: {
    borderColor: colors.primary,
    backgroundColor: colors.primaryMuted
  },
  linkFooter: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    paddingTop: spacing.md
  }
});

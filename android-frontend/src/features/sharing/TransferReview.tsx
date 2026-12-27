import { FlatList, Pressable, StyleSheet, View } from 'react-native';
import { Square, SquareCheck } from 'lucide-react-native';
import { layout } from '../../components/layout';
import { Card } from '../../components/Card';
import { AppText, Caption } from '../../components/AppText';
import { Button } from '../../components/Button';
import { Sheet } from '../../components/Sheet';
import { PillButton, TextField } from '../../components/Form';
import { colors, spacing, radii } from '../../theme';
import { useTransferReview, amount, describe, evidence, explanation, pairKey } from './useTransferReview';

export function TransferReview() {
  const r = useTransferReview();
  return (
    <Card>
      <AppText weight="semibold">Historical transfers</AppText>
      <Caption>Compare opposite amounts in different accounts up to three days apart.</Caption>
      <PillButton disabled={r.busy} label="Review transfers" onPress={() => void r.review()} />
      <Sheet
        visible={r.open}
        title="Historical transfers"
        subtitle={r.hidden ? `${r.hidden} selected outside filter` : r.summary}
        onClose={r.close}
        size="tall"
        headerRight={
          <Button variant="ghost" size="sm" disabled={r.busy} onPress={r.count ? r.clear : () => void r.review()}>
            {r.count ? 'Clear' : 'Refresh'}
          </Button>
        }
        footer={
          <View style={s.footer}>
            <Button
              style={layout.fill}
              size="sm"
              variant="secondary"
              disabled={r.busy || !r.count}
              onPress={() => void r.review('separate')}
            >
              Keep separate
            </Button>
            <Button style={layout.fill} size="sm" disabled={r.busy || !r.count} onPress={() => void r.review('link')}>
              {'Link selected (' + r.count + ')'}
            </Button>
          </View>
        }
      >
        <View style={s.body}>
          <TextField
            accessibilityLabel="Search transfers"
            placeholder="Account, payee, amount or date"
            value={r.query}
            editable={!r.busy}
            onChangeText={r.setQuery}
          />
          {r.message ? (
            <AppText accessibilityLiveRegion="polite" variant="caption">
              {r.message}
            </AppText>
          ) : null}
          <FlatList
            data={r.visible}
            keyboardShouldPersistTaps="handled"
            keyboardDismissMode="on-drag"
            keyExtractor={pairKey}
            ListHeaderComponent={
              <Caption style={s.note}>{explanation}</Caption>
            }
            renderItem={({ item: p }) => {
              const checked = r.checked(p),
                blocked = r.conflicts(p);
              const Box = checked ? SquareCheck : Square;
              return (
                <Pressable
                  accessibilityRole="checkbox"
                  accessibilityState={{ checked, disabled: blocked || r.busy }}
                  disabled={r.busy || blocked}
                  onPress={() => r.toggle(p)}
                  style={[s.pair, checked && s.selected, blocked && layout.disabled]}
                >
                  <View style={layout.rowSm}>
                    <Box color={checked ? colors.primary : colors.muted} size={21} />
                    <AppText variant="heading" tabular>
                      {amount(p)}
                    </AppText>
                  </View>
                  {p.ambiguous ? (
                    <AppText variant="caption" tone="danger">
                      Multiple possible matches
                    </AppText>
                  ) : null}
                  <AppText variant="caption" tone={p.referenceMatch ? 'primary' : 'muted'}>
                    {evidence(p)}
                  </AppText>
                  {[p.debit, p.credit].map((e, i) => (
                    <View key={e.id}>
                      <AppText weight="semibold">
                        {i ? 'To' : 'From'} · {e.account}
                      </AppText>
                      <Caption>{describe(e)}</Caption>
                    </View>
                  ))}
                </Pressable>
              );
            }}
          />
        </View>
      </Sheet>
    </Card>
  );
}
const s = StyleSheet.create({
  body: { flex: 1, paddingHorizontal: spacing.lg, gap: spacing.sm },
  footer: { flexDirection: 'row', gap: spacing.sm, paddingHorizontal: spacing.md },
  note: { marginBottom: spacing.md },
  pair: {
    padding: spacing.md,
    gap: spacing.sm,
    borderWidth: 1,
    borderColor: colors.borderLight,
    borderRadius: radii.md,
    marginBottom: spacing.sm
  },
  selected: { backgroundColor: colors.primaryMuted, borderColor: colors.primary }
});

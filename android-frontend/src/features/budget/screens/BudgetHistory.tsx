import { EditOnly } from '../../sharing/EditOnly';
import { useState } from 'react';
import { ActivityIndicator, Alert, Pressable, ScrollView, StyleSheet, View } from 'react-native';
import {
  ArrowLeft,
  ArrowRightLeft,
  CalendarDays,
  ChevronDown,
  ChevronRight,
  Pencil,
  RefreshCw,
  Undo2,
  Users,
} from 'lucide-react-native';
import { AppText } from '../../../components/AppText';
import { Sheet } from '../../../components/Sheet';
import { Button } from '../../../components/Button';
import { colors, radii, spacing } from '../../../theme';
import { useHistory } from '../useHistory';
import { money, type Detail } from '../historyDisplay';

function Changes({ rows }: { rows: Detail[] }) {
  return (
    <View style={styles.panel}>
      {rows.map((row, index) => (
        <View key={index} style={[styles.change, index > 0 && styles.divider]}>
          <AppText weight="semibold">{row.label}</AppText>
          {row.fields.map((field, i) => (
            <AppText key={i} muted tabular>
              {field}
            </AppText>
          ))}
        </View>
      ))}
    </View>
  );
}

export function BudgetHistory({ month, refresh }: { month: string; refresh: () => void }) {
  const [open, setOpen] = useState(false);
  const [selected, setSelected] = useState<string | null>(null);
  const h = useHistory(refresh, month);
  const current = h.items.find((item) => item.id === selected);
  const back = () => {
    h.cancel();
    setSelected(null);
  };
  const plan = h.plan;
  const saveLabel = plan?.revision ? 'Replace original plan' : 'Save original plan';
  const PlanChevron = h.showPlan ? ChevronDown : ChevronRight;
  return (
    <>
      <Button
        size="sm"
        variant="ghost"
        onPress={() => {
          back();
          setOpen(true);
          void h.load();
        }}
      >
        History
      </Button>
      <Sheet
        visible={open}
        size="tall"
        title="Budget history"
        onClose={() => setOpen(false)}
        headerRight={
          !current && (
            <Pressable
              accessibilityRole="button"
              accessibilityLabel="Refresh history"
              style={styles.control}
              disabled={h.busy}
              onPress={() => void h.load()}
            >
              {h.busy ? (
                <ActivityIndicator color={colors.primary} />
              ) : (
                <RefreshCw size={18} color={colors.muted} />
              )}
            </Pressable>
          )
        }
        footer={
          current?.canUndo &&
          (current.reversal ? (
            <View style={styles.row}>
              <Button variant="secondary" disabled={h.busy} onPress={h.cancel}>
                Cancel
              </Button>
              <EditOnly><Button style={styles.fill} disabled={h.busy} onPress={() => void h.confirm()}>
                Confirm undo
              </Button></EditOnly>
            </View>
          ) : (
            <EditOnly><Button variant="secondary" disabled={h.busy} onPress={() => void h.review(current.id)}>
              {h.busy ? 'Loading…' : 'Preview undo'}
            </Button></EditOnly>
          ))
        }
      >
        {h.error ? <AppText tone="danger">{h.error}</AppText> : null}
        {current && (
          <>
            <Pressable accessibilityRole="button" onPress={back} style={[styles.row, styles.back]}>
              <ArrowLeft size={17} color={colors.primary} />
              <AppText tone="primary" weight="semibold">
                All activity
              </AppText>
            </Pressable>
            <ScrollView key={current.reversal ? 'preview' : 'details'} contentContainerStyle={styles.detail}>
              <AppText variant="heading">{current.reversal ? 'After undo' : current.action}</AppText>
              <AppText variant="caption" muted>
                {current.actor} · {current.day} · {current.time}
              </AppText>
              {current.reversed && <AppText tone="primary">Undone</AppText>}
              <Changes rows={current.reversal ?? current.details} />
            </ScrollView>
          </>
        )}
        <ScrollView style={current && styles.hidden} contentContainerStyle={styles.feed}>
          {plan && (
            <View style={styles.panel}>
              <Pressable
                accessibilityRole="button"
                accessibilityState={{ expanded: h.showPlan }}
                onPress={h.togglePlan}
                style={[styles.row, styles.plan]}
              >
                <CalendarDays color={colors.primary} size={20} />
                <View style={styles.fill}>
                  <AppText weight="semibold">{h.planTitle} plan</AppText>
                  <AppText variant="caption" muted>
                    {h.planStatus}
                  </AppText>
                </View>
                <PlanChevron color={colors.muted} size={18} />
              </Pressable>
              {h.showPlan && (
                <View style={styles.change}>
                  {!plan.revision && (
                    <AppText muted>Save this month’s assignments to compare them with later changes.</AppText>
                  )}
                  {plan.canWrite && (
                    <Button
                      size="sm"
                      disabled={h.busy}
                      onPress={() =>
                        Alert.alert(saveLabel, 'Use current assignments for ' + h.planTitle + '?', [
                          { text: 'Cancel', style: 'cancel' },
                          { text: 'Save', onPress: () => void h.savePlan() },
                        ])
                      }
                    >
                      {saveLabel}
                    </Button>
                  )}
                  {plan.revision > 0 &&
                    plan.lines.map((line, index) => (
                      <View key={index} style={[styles.comparison, styles.divider]}>
                        <AppText weight="semibold">{line.name}</AppText>
                        <AppText tabular>
                          Assigned {money(line.original)} → {money(line.current)}
                        </AppText>
                        <AppText variant="caption" muted tabular>
                          Opening {money(line.opening)} · Activity {money(line.activity)}
                        </AppText>
                      </View>
                    ))}
                </View>
              )}
            </View>
          )}
          {!h.busy && !h.error && !h.items.length && (
            <AppText muted>New assignments, moves and transaction changes will appear here.</AppText>
          )}
          {h.items.map((item, index) => {
            const Icon =
              item.kind === 'SET_ACCOUNT_OWNERS'
                ? Users
                : item.kind === 'MOVE_MONEY'
                  ? ArrowRightLeft
                  : item.kind === 'UNDO' || item.reversed
                    ? Undo2
                    : Pencil;
            const first = h.items[index - 1]?.day !== item.day;
            return (
              <View key={item.id}>
                {first && (
                  <AppText style={styles.day} weight="bold">
                    {item.day}
                  </AppText>
                )}
                <Pressable
                  accessibilityRole="button"
                  accessibilityHint="Show change details"
                  onPress={() => setSelected(item.id)}
                  style={({ pressed }) => [styles.entry, !first && styles.divider, pressed && styles.pressed]}
                >
                  <View style={styles.icon}>
                    <Icon size={16} color={colors.primary} />
                  </View>
                  <View style={styles.fill}>
                    <View style={styles.row}>
                      <AppText style={styles.fill} numberOfLines={1} weight="semibold">
                        {item.title}
                      </AppText>
                      <AppText variant="caption" muted tabular>
                        {item.time}
                      </AppText>
                    </View>
                    {!!item.summary && <AppText numberOfLines={2}>{item.summary}</AppText>}
                    <AppText variant="caption" muted>
                      {item.actor}
                      {item.reversed ? ' · Undone' : ''}
                    </AppText>
                  </View>
                  <ChevronRight size={16} color={colors.muted} />
                </Pressable>
              </View>
            );
          })}
          {h.more && (
            <Button variant="secondary" disabled={h.busy} onPress={() => void h.load(true)}>
              Older activity
            </Button>
          )}
        </ScrollView>
      </Sheet>
    </>
  );
}

const styles = StyleSheet.create({
  feed: { paddingVertical: spacing.sm, paddingHorizontal: spacing.xs },
  hidden: { display: 'none' },
  row: { flexDirection: 'row', alignItems: 'center', gap: spacing.sm },
  control: { width: 44, height: 44, alignItems: 'center', justifyContent: 'center' },
  back: { minHeight: 44, alignSelf: 'flex-start' },
  fill: { flex: 1, gap: 3 },
  detail: { gap: spacing.sm, paddingBottom: spacing.lg },
  panel: { backgroundColor: colors.surfaceStrong, borderRadius: radii.md },
  plan: { padding: spacing.md, gap: spacing.md },
  comparison: { paddingTop: spacing.sm, marginTop: spacing.sm, gap: spacing.xs },
  change: { padding: spacing.md, gap: spacing.sm },
  divider: { borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: colors.borderLight },
  day: { marginTop: spacing.lg, marginBottom: spacing.xs, color: colors.primary },
  entry: { flexDirection: 'row', gap: spacing.sm, paddingVertical: spacing.md, alignItems: 'center' },
  icon: {
    backgroundColor: colors.primaryMuted,
    width: 32,
    height: 32,
    borderRadius: 16,
    alignSelf: 'flex-start',
    alignItems: 'center',
    justifyContent: 'center',
  },
  pressed: { opacity: 0.65 },
});

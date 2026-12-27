import { useCallback, useEffect, useState } from 'react';
import { Alert, Pressable, RefreshControl, StyleSheet, View } from 'react-native';
import { Brain, ChevronRight } from 'lucide-react-native';
import { useAppSelector } from '../../app/hooks';
import { AppText } from '../../components/AppText';
import { Button } from '../../components/Button';
import { Card } from '../../components/Card';
import { EmptyState } from '../../components/EmptyState';
import { ErrorNote, TextField } from '../../components/Form';
import { PickerModal } from '../../components/Picker';
import { Screen } from '../../components/Screen';
import { Sheet } from '../../components/Sheet';
import { StackHeader } from '../../components/StackHeader';
import { colors, spacing } from '../../theme';
import { apiClient } from '../../utils/api';
import { errorMessage } from '../../utils/errors';
import { selectSelectedBudget } from '../budget/store/budgetSlice';
import { usePickerOptions } from '../transactions/usePickerOptions';
import { basisText, learnedSections, placeText, type Learned } from './learned';

const isFiled = (item: Learned) => item.kind === 'merchant' || item.kind === 'category';

function LearnedRow({ item, divider, onPress }: { item: Learned; divider: boolean; onPress?: () => void }) {
  const basis = basisText(item);
  return (
    <Pressable
      accessibilityRole={onPress ? 'button' : undefined}
      disabled={!onPress}
      onPress={onPress}
      style={({ pressed }) => [styles.row, divider && styles.divider, pressed && styles.pressed]}
    >
      <View style={styles.rowText}>
        <AppText weight="medium">{item.name}</AppText>
        {isFiled(item) ? (
          <AppText variant="caption" muted={item.state !== 'settled'}>
            {placeText(item)}
          </AppText>
        ) : null}
        {basis ? (
          <AppText variant="caption" tone="faint">
            {basis}
          </AppText>
        ) : null}
      </View>
      {onPress ? <ChevronRight size={18} color={colors.faint} /> : null}
    </Pressable>
  );
}

function BudgetMemory({ canEdit }: { canEdit: boolean }) {
  const { categoryOptions } = usePickerOptions();
  const [learned, setLearned] = useState<Learned[]>();
  const [failed, setFailed] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [search, setSearch] = useState('');
  const [open, setOpen] = useState<Learned>();
  const [picking, setPicking] = useState<Learned>();
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      setLearned(await apiClient.get<Learned[]>('memory'));
      setFailed(false);
    } catch {
      setFailed(true);
    }
  }, []);
  useEffect(() => {
    void load();
  }, [load]);

  const refresh = async () => {
    setRefreshing(true);
    await load();
    setRefreshing(false);
  };

  const run = async (action: () => Promise<unknown>, failure: string) => {
    setBusy(true);
    try {
      await action();
    } catch (err) {
      Alert.alert(failure, errorMessage(err, 'Try again.'));
    }
    setOpen(undefined);
    await load();
    setBusy(false);
  };
  const correct = (item: Learned, categoryId: string | null) =>
    run(() => apiClient.put(`memory/${item.id}`, { categoryId }), 'Could not change this');
  const forget = (item: Learned) =>
    Alert.alert(`Forget ${item.name}?`, 'Every choice behind it is forgotten too.', [
      { text: 'Keep', style: 'cancel' },
      {
        text: 'Forget',
        style: 'destructive',
        onPress: () => void run(() => apiClient.delete(`memory/${item.id}`), 'Could not forget this')
      }
    ]);

  const sections = learnedSections(learned ?? [], search);
  return (
    <Screen
      style={styles.screen}
      refreshControl={<RefreshControl refreshing={refreshing} onRefresh={() => void refresh()} tintColor={colors.primary} />}
    >
      <StackHeader title="What Pennywise learned" />
      <AppText variant="caption" muted>
        Pennywise uses this to suggest categories. It comes from the choices people make in this budget, and changing it
        here doesn't move past payments.
      </AppText>
      {failed ? (
        <>
          <ErrorNote>Could not load what Pennywise learned.</ErrorNote>
          <Button size="sm" onPress={() => void load()}>
            Try again
          </Button>
        </>
      ) : null}
      {learned?.length ? (
        <TextField
          accessibilityLabel="Search what Pennywise learned"
          placeholder="Search a payee, thing or category"
          value={search}
          onChangeText={setSearch}
        />
      ) : null}
      {learned?.length === 0 ? (
        <EmptyState
          icon={<Brain size={24} color={colors.primary} />}
          title="Nothing yet"
          body="Approve or correct a few payments and what they teach shows up here."
        />
      ) : null}
      {learned?.length && !sections.length ? <AppText muted>Nothing matches “{search.trim()}”.</AppText> : null}
      {sections.map(({ title, items }) => (
        <View key={title} style={styles.section}>
          <AppText weight="medium">{title}</AppText>
          <Card style={styles.list}>
            {items.map((item, index) => (
              <LearnedRow
                key={item.id}
                item={item}
                divider={index > 0}
                onPress={canEdit ? () => setOpen(item) : undefined}
              />
            ))}
          </Card>
        </View>
      ))}

      {open ? (
        <Sheet visible title={open.name} subtitle={isFiled(open) ? placeText(open) : undefined} onClose={() => setOpen(undefined)}>
          <View style={styles.actions}>
            {isFiled(open) ? (
              <Button
                variant="secondary"
                disabled={busy}
                onPress={() => {
                  setPicking(open);
                  setOpen(undefined);
                }}
              >
                Choose a category
              </Button>
            ) : null}
            {open.kind === 'merchant' && open.state !== 'depends' ? (
              <Button variant="secondary" disabled={busy} onPress={() => void correct(open, null)}>
                It depends on the payment
              </Button>
            ) : null}
            <Button variant="danger" disabled={busy} onPress={() => forget(open)}>
              Forget
            </Button>
          </View>
        </Sheet>
      ) : null}
      {picking ? (
        <PickerModal
          visible
          title={picking.name}
          options={categoryOptions}
          selectedId={picking.state === 'settled' ? picking.places[0]?.categoryId : null}
          searchPlaceholder="Search categories"
          onSelect={(id) => {
            setPicking(undefined);
            if (id) void correct(picking, id);
          }}
          onClose={() => setPicking(undefined)}
        />
      ) : null}
    </Screen>
  );
}

/** What the selected budget's agents remember, to see, correct or drop. */
export function LearnedScreen() {
  const budget = useAppSelector(selectSelectedBudget);
  return <BudgetMemory key={budget?.id} canEdit={budget?.role !== 'viewer'} />;
}

const styles = StyleSheet.create({
  screen: { gap: spacing.xl },
  section: { gap: spacing.sm },
  list: { paddingVertical: spacing.xs },
  row: { flexDirection: 'row', alignItems: 'center', gap: spacing.md, paddingVertical: spacing.md },
  rowText: { flex: 1, minWidth: 0 },
  divider: { borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: colors.border },
  pressed: { opacity: 0.6 },
  actions: { gap: spacing.sm, paddingBottom: spacing.md }
});

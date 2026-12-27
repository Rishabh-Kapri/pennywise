import { useState } from 'react';
import { Alert, FlatList, Pressable, StyleSheet, View } from 'react-native';
import { Users } from 'lucide-react-native';
import { useAppDispatch } from '../../../app/hooks';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { EmptyState } from '../../../components/EmptyState';
import { layout } from '../../../components/layout';
import { PickerModal } from '../../../components/Picker';
import { colors, radii, spacing } from '../../../theme';
import type { DuplicateGroup } from '../payeeUtils';
import { mergePayees } from '../store/payeeSlice';
import type { Payee, PayeeStats } from '../types';
import { errorText } from '../../../utils/errors';

/** Payees that look like the same merchant, each group with a way to merge it into one. */
export function DuplicateGroups({
  groups,
  payees,
  statsById,
  onOpen
}: {
  groups: DuplicateGroup[];
  payees: Payee[];
  statsById: Record<string, PayeeStats>;
  onOpen: (payeeId: string) => void;
}) {
  const dispatch = useAppDispatch();
  const [merging, setMerging] = useState<{ ids: string[]; target: string } | null>(null);
  const nameOf = (id: string) => payees.find((payee) => payee.id === id)?.name;

  const merge = async (targetId: string, ids: string[]) => {
    try {
      const result = await dispatch(mergePayees({ targetId, sourceIds: ids.filter((id) => id !== targetId) })).unwrap();
      Alert.alert('Merged', `${result.mergedPayees} payees and ${result.transactions} transactions moved.`);
      setMerging(null);
    } catch (err) {
      Alert.alert("Couldn't merge", errorText(err));
    }
  };

  const confirmMerge = (targetId: string, ids: string[]) => {
    const others = ids.length - 1;
    Alert.alert(
      `Keep ${nameOf(targetId)}?`,
      `${others} other ${others === 1 ? 'payee is' : 'payees are'} merged into it.`,
      [
        { text: 'Cancel', style: 'cancel' },
        { text: 'Merge', onPress: () => void merge(targetId, ids) }
      ]
    );
  };

  return (
    <>
      <FlatList
        data={groups}
        keyExtractor={(group) => group.key}
        contentContainerStyle={styles.list}
        ListHeaderComponent={
          <Caption style={styles.note}>
            Payees whose names look like the same merchant. Merging moves transactions and rules to the one you keep.
          </Caption>
        }
        ListEmptyComponent={
          <EmptyState icon={<Users size={26} color={colors.primary} />} title="No duplicates" body="Every payee name looks distinct." />
        }
        renderItem={({ item: group }) => (
          <View style={styles.card}>
            {group.payees.map((payee) => (
              <Pressable key={payee.id} style={styles.row} onPress={() => onOpen(payee.id as string)}>
                <AppText numberOfLines={1} style={layout.grow}>
                  {payee.name}
                </AppText>
                <AppText variant="caption" tone="faint">
                  {statsById[payee.id as string]?.transactionCount ?? 0} txns
                </AppText>
              </Pressable>
            ))}
            <Button
              size="sm"
              onPress={() =>
                setMerging({ ids: group.payees.map((payee) => payee.id as string), target: group.suggestedTargetId })
              }
            >
              Merge…
            </Button>
          </View>
        )}
      />

      <PickerModal
        visible={merging !== null}
        title="Keep which payee?"
        options={(merging?.ids ?? []).map((id) => ({
          id,
          label: nameOf(id) ?? id,
          sublabel: `${statsById[id]?.transactionCount ?? 0} transactions${id === merging?.target ? ' · suggested' : ''}`
        }))}
        selectedId={merging?.target}
        onClose={() => setMerging(null)}
        onSelect={(id) => {
          if (id && merging) confirmMerge(id, merging.ids);
        }}
      />
    </>
  );
}

const styles = StyleSheet.create({
  list: {
    gap: spacing.xs,
    paddingBottom: spacing.xxl
  },
  note: {
    marginBottom: spacing.sm
  },
  card: {
    gap: spacing.sm,
    backgroundColor: colors.surface,
    borderRadius: radii.lg,
    padding: spacing.md,
    marginBottom: spacing.sm
  },
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    paddingVertical: spacing.xs
  }
});

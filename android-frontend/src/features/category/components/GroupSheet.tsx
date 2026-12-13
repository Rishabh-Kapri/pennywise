import { useState } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { ChevronRight, Pencil, Plus } from 'lucide-react-native';
import { useAppDispatch, useAppSelector } from '../../../app/hooks';
import { AppText } from '../../../components/AppText';
import { ErrorNote } from '../../../components/Form';
import { Sheet } from '../../../components/Sheet';
import { colors, radii, spacing } from '../../../theme';
import { createCategory, createCategoryGroup, fetchAllCategoryGroups, renameCategoryGroup } from '../store/categorySlice';
import type { CategoryGroup } from '../types';
import { RenameForm } from './CategoryActionsSheet';

type Mode = 'menu' | 'add' | 'rename' | 'newGroup';

/**
 * A budget group's actions: add a category to it, rename it. With no group,
 * creates a new one (the web's add-category row and group rename button).
 */
export function GroupSheet({ group, month, onClose }: { group: CategoryGroup | null; month: string; onClose: () => void }) {
  const dispatch = useAppDispatch();
  const budgetId = useAppSelector((state) => state.budgets.selectedBudget?.id ?? '');
  const [mode, setMode] = useState<Mode>(group ? 'menu' : 'newGroup');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const run = async (work: () => Promise<unknown>) => {
    setBusy(true);
    setError(null);
    try {
      await work();
      dispatch(fetchAllCategoryGroups(month));
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Please try again.');
      setBusy(false);
    }
  };

  const titles: Record<Mode, string> = {
    menu: group?.name ?? '',
    add: `New category in ${group?.name ?? ''}`,
    rename: 'Rename group',
    newGroup: 'New group'
  };

  return (
    <Sheet visible title={titles[mode]} onClose={onClose}>
      {mode === 'menu' ? (
        <View style={styles.list}>
          <Row icon={<Plus size={18} color={colors.primary} />} label="Add a category" onPress={() => setMode('add')} />
          <Row icon={<Pencil size={18} color={colors.primary} />} label="Rename group" onPress={() => setMode('rename')} />
        </View>
      ) : null}
      {mode === 'add' && group?.id ? (
        <RenameForm
          label="Category name"
          initial=""
          busy={busy}
          onSave={(name) => void run(() => dispatch(createCategory({ name, budgetId, categoryGroupId: group.id as string })).unwrap())}
        />
      ) : null}
      {mode === 'rename' && group ? (
        <RenameForm label="Group name" initial={group.name} busy={busy} onSave={(name) => void run(() => dispatch(renameCategoryGroup({ group, name })).unwrap())} />
      ) : null}
      {mode === 'newGroup' ? (
        <RenameForm label="Group name" initial="" busy={busy} onSave={(name) => void run(() => dispatch(createCategoryGroup({ name, budgetId })).unwrap())} />
      ) : null}
      {error ? <ErrorNote>{error}</ErrorNote> : null}
    </Sheet>
  );
}

function Row({ icon, label, onPress }: { icon: React.ReactNode; label: string; onPress: () => void }) {
  return (
    <Pressable accessibilityRole="button" onPress={onPress} style={({ pressed }) => [styles.row, pressed && styles.pressed]}>
      {icon}
      <AppText weight="semibold" style={styles.grow}>
        {label}
      </AppText>
      <ChevronRight size={16} color={colors.faint} />
    </Pressable>
  );
}

const styles = StyleSheet.create({
  list: { gap: 2 },
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    paddingVertical: spacing.md,
    paddingHorizontal: spacing.sm,
    borderRadius: radii.md
  },
  pressed: { opacity: 0.7 },
  grow: { flex: 1, minWidth: 0 }
});

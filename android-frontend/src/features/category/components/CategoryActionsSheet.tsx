import { useMemo, useState, type ReactNode } from 'react';
import { Modal, Pressable, StyleSheet, View } from 'react-native';
import { ArrowRightLeft, ChevronRight, Eye, EyeOff, FolderInput, Pencil } from 'lucide-react-native';
import { useAppDispatch, useAppSelector } from '../../../app/hooks';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { ErrorNote, TextField } from '../../../components/Form';
import { PickerField, PickerOverlay, type PickerOption } from '../../../components/Picker';
import { SheetOverlay } from '../../../components/Sheet';
import { colors, radii, spacing } from '../../../theme';
import { formatCurrency } from '../../../utils/date';
import { evaluateAmount } from '../../../utils/expression';
import { fetchAllCategoryGroups, fetchInflowAmount, isUserGroup, updateCategory, updateCategoryBudget } from '../store/categorySlice';
import type { Category } from '../types';

type Mode = 'menu' | 'rename' | 'move' | 'money';
const READY_TO_ASSIGN = '__ready';

/**
 * A category's actions (the web's CategoryActions menu and MovePopover):
 * rename, move to another group, hide or unhide, and move money. Opens on
 * the money move when `startWith` says so.
 */
export function CategoryActionsSheet({
  category,
  month,
  startWith = 'menu',
  onClose
}: {
  category: Category;
  month: string;
  startWith?: Mode;
  onClose: () => void;
}) {
  const dispatch = useAppDispatch();
  const groups = useAppSelector((state) => state.categories.allCategoryGroups);
  const [mode, setMode] = useState<Mode>(startWith);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  // the money move's other side; its picker sits beside the sheet, not in it
  const [otherId, setOtherId] = useState<string | null>(null);
  const [picking, setPicking] = useState(false);
  const options = useMoveOptions(category, month);

  const run = async (work: () => Promise<unknown>) => {
    setBusy(true);
    setError(null);
    try {
      await work();
      dispatch(fetchAllCategoryGroups(month));
      dispatch(fetchInflowAmount());
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Please try again.');
      setBusy(false);
    }
  };

  const change = (changes: Parameters<typeof updateCategory>[0]['changes']) =>
    run(() => dispatch(updateCategory({ category, changes })).unwrap());

  const titles: Record<Mode, string> = {
    menu: category.name,
    rename: 'Rename category',
    move: `Move ${category.name} to`,
    money: (category.balance?.[month] ?? 0) < 0 ? 'Cover overspending' : 'Move money'
  };

  return (
    <Modal visible transparent statusBarTranslucent navigationBarTranslucent animationType="slide" onRequestClose={onClose}>
      <SheetOverlay title={titles[mode]} onClose={onClose} size={mode === 'move' ? 'tall' : 'auto'}>
        {mode === 'menu' ? (
          <View style={styles.list}>
            <MenuRow icon={<ArrowRightLeft size={18} color={colors.primary} />} label="Move money" onPress={() => setMode('money')} />
            <MenuRow icon={<Pencil size={18} color={colors.primary} />} label="Rename" onPress={() => setMode('rename')} />
            <MenuRow icon={<FolderInput size={18} color={colors.primary} />} label="Move to group" onPress={() => setMode('move')} />
            <MenuRow
              icon={category.hidden ? <Eye size={18} color={colors.primary} /> : <EyeOff size={18} color={colors.primary} />}
              label={category.hidden ? 'Unhide' : 'Hide'}
              detail={category.hidden ? undefined : 'Hidden categories leave the budget list; their money stays.'}
              onPress={() => void change({ hidden: !category.hidden })}
            />
          </View>
        ) : null}

        {mode === 'rename' ? <RenameForm initial={category.name} busy={busy} onSave={(name) => void change({ name })} /> : null}

        {mode === 'move' ? (
          <View style={styles.list}>
            {groups.filter(isUserGroup).map((group) => {
              const current = group.id === category.categoryGroupId;
              return (
                <MenuRow
                  key={group.id}
                  label={group.name}
                  detail={current ? 'Current group' : undefined}
                  disabled={current || busy}
                  onPress={() => group.id && void change({ categoryGroupId: group.id })}
                />
              );
            })}
          </View>
        ) : null}

        {mode === 'money' ? (
          <MoveMoney
            category={category}
            month={month}
            busy={busy}
            run={run}
            otherId={otherId}
            otherLabel={options.find((option) => option.id === otherId)?.label ?? null}
            onPick={() => setPicking(true)}
          />
        ) : null}

        {error ? <ErrorNote>{error}</ErrorNote> : null}
      </SheetOverlay>
      {picking ? (
        <PickerOverlay
          title={(category.balance?.[month] ?? 0) < 0 ? 'Take money from' : 'Move money to'}
          options={options}
          selectedId={otherId}
          searchPlaceholder="Search categories"
          onSelect={(id) => {
            setOtherId(id);
            setPicking(false);
          }}
          onClose={() => setPicking(false)}
        />
      ) : null}
    </Modal>
  );
}

function MenuRow({
  icon,
  label,
  detail,
  onPress,
  disabled
}: {
  icon?: ReactNode;
  label: string;
  detail?: string;
  onPress: () => void;
  disabled?: boolean;
}) {
  return (
    <Pressable
      accessibilityRole="button"
      disabled={disabled}
      onPress={onPress}
      style={({ pressed }) => [styles.menuRow, pressed && styles.pressed, disabled && styles.disabled]}
    >
      {icon}
      <View style={styles.grow}>
        <AppText weight="semibold">{label}</AppText>
        {detail ? (
          <AppText variant="caption" muted>
            {detail}
          </AppText>
        ) : null}
      </View>
      {disabled ? null : <ChevronRight size={16} color={colors.faint} />}
    </Pressable>
  );
}

export function RenameForm({
  initial,
  busy,
  onSave,
  label = 'Name'
}: {
  initial: string;
  busy: boolean;
  onSave: (name: string) => void;
  label?: string;
}) {
  const [name, setName] = useState(initial);
  const trimmed = name.trim();
  return (
    <View style={styles.form}>
      <TextField
        label={label}
        value={name}
        onChangeText={setName}
        autoFocus
        maxLength={100}
        onSubmitEditing={() => trimmed && onSave(trimmed)}
      />
      <Button disabled={busy || !trimmed || trimmed === initial} onPress={() => onSave(trimmed)}>
        {busy ? 'Saving…' : 'Save'}
      </Button>
    </View>
  );
}

/**
 * Moves money between categories for the month. A positive balance moves out
 * of this category; an overspent one is covered from the chosen one. Both
 * sides are changes to what's assigned; Ready to Assign has no row to change.
 */
function useMoveOptions(category: Category, month: string): PickerOption[] {
  const groups = useAppSelector((state) => state.categories.allCategoryGroups);
  return useMemo(
    () => [
      { id: READY_TO_ASSIGN, label: 'Ready to Assign' },
      ...groups.filter(isUserGroup).flatMap((group) =>
        group.categories
          .filter((item) => item.id && item.id !== category.id)
          .map((item) => ({
            id: item.id as string,
            label: item.name,
            sublabel: `${formatCurrency(item.balance?.[month] ?? 0)} available`,
            group: group.name
          }))
      )
    ],
    [groups, category.id, month]
  );
}

function MoveMoney({
  category,
  month,
  busy,
  run,
  otherId,
  otherLabel,
  onPick
}: {
  category: Category;
  month: string;
  busy: boolean;
  run: (work: () => Promise<unknown>) => Promise<void>;
  otherId: string | null;
  otherLabel: string | null;
  onPick: () => void;
}) {
  const dispatch = useAppDispatch();
  const groups = useAppSelector((state) => state.categories.allCategoryGroups);
  const available = category.balance?.[month] ?? 0;
  const covering = available < 0;
  const [amount, setAmount] = useState(available ? String(Math.abs(available)) : '');
  const [error, setError] = useState<string | null>(null);

  const assignedOf = (id: string) => {
    for (const group of groups) {
      const found = group.categories.find((item) => item.id === id);
      if (found) return found.budgeted?.[month] ?? 0;
    }
    return 0;
  };

  const move = () => {
    const value = evaluateAmount(amount);
    if (value === null || !Number.isFinite(value) || value <= 0) {
      setError('Enter an amount more than 0, or a sum like 1200+300');
      return;
    }
    if (!otherId) {
      setError(covering ? 'Pick where the money comes from' : 'Pick where the money goes');
      return;
    }
    setError(null);
    const rounded = Math.round(value * 100) / 100;
    const other = otherId === READY_TO_ASSIGN ? null : otherId;
    const from = covering ? other : (category.id ?? null);
    const to = covering ? (category.id ?? null) : other;
    void run(async () => {
      if (from)
        await dispatch(
          updateCategoryBudget({
            categoryId: from,
            month,
            budgeted: assignedOf(from) - rounded
          })
        ).unwrap();
      if (to)
        await dispatch(
          updateCategoryBudget({
            categoryId: to,
            month,
            budgeted: assignedOf(to) + rounded
          })
        ).unwrap();
    });
  };

  return (
    <View style={styles.form}>
      <AppText variant="caption" muted>
        {covering
          ? `${category.name} is overspent by ${formatCurrency(-available)}.`
          : `${formatCurrency(available)} available in ${category.name}.`}
      </AppText>
      <TextField label="Amount" value={amount} onChangeText={setAmount} keyboardType="decimal-pad" placeholder="0" />
      <PickerField label={covering ? 'From' : 'To'} value={otherLabel} placeholder="Choose a category" onPress={onPick} />
      {error ? <ErrorNote>{error}</ErrorNote> : null}
      <Button disabled={busy} onPress={move}>
        {busy ? 'Moving…' : 'Move'}
      </Button>
    </View>
  );
}

const styles = StyleSheet.create({
  list: { gap: 2 },
  menuRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    paddingVertical: spacing.md,
    paddingHorizontal: spacing.sm,
    borderRadius: radii.md
  },
  pressed: { opacity: 0.7 },
  disabled: { opacity: 0.5 },
  grow: { flex: 1, minWidth: 0 },
  form: { gap: spacing.md }
});

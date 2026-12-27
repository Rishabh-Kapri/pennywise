import { useCanEdit } from '../../sharing/useCanEdit';
import { EditOnly } from '../../sharing/EditOnly';
import { useEffect, useMemo, useState } from 'react';
import { Alert, Modal, Pressable, RefreshControl, ScrollView, StyleSheet, View } from 'react-native';
import { Pause, Pencil, Play, Plus, Repeat, Trash2 } from 'lucide-react-native';
import { useAppDispatch, useAppSelector } from '../../../app/hooks';
import { AmountKeypad, ExpressionPreview, pressKey } from '../../../components/AmountKeypad';
import { AppText } from '../../../components/AppText';
import { CircleButton } from '../../../components/Blocks';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { DatePickerOverlay } from '../../../components/DatePicker';
import { EmptyState } from '../../../components/EmptyState';
import { ChoiceChips, ErrorNote, PillButton, SwitchRow, TextField } from '../../../components/Form';
import { PickerField, PickerOverlay } from '../../../components/Picker';
import { Screen } from '../../../components/Screen';
import { SheetOverlay } from '../../../components/Sheet';
import { StackHeader } from '../../../components/StackHeader';
import { colors, radii, spacing } from '../../../theme';
import { LoadingState } from '../../../utils/constants';
import { formatCurrency, formatShortDate, todayKey } from '../../../utils/date';
import { errorMessage } from '../../../utils/errors';
import { evaluateAmount } from '../../../utils/expression';
import { usePickerOptions } from '../../transactions/usePickerOptions';
import {
  createRecurringTransaction,
  deleteRecurringTransaction,
  fetchRecurringTransactions,
  runRecurringTransactions,
  selectRecurringError,
  selectRecurringLastRun,
  selectRecurringLoading,
  selectRecurringRules,
  selectRecurringSaving,
  updateRecurringTransaction
} from '../store/recurringSlice';
import {
  describeSchedule,
  type RecurringFrequency,
  type RecurringTransaction,
  type RecurringTransactionDraft
} from '../types';

const FREQUENCIES = [
  { value: 'DAILY', label: 'Days' },
  { value: 'WEEKLY', label: 'Weeks' },
  { value: 'MONTHLY', label: 'Months' },
  { value: 'YEARLY', label: 'Years' }
] as const;

const DIRECTIONS = [
  { value: 'outflow', label: 'Outflow' },
  { value: 'inflow', label: 'Inflow' }
] as const;

const MODES = [
  { value: 'create', label: 'Add the transaction' },
  { value: 'track', label: 'Wait for the payment' }
] as const;

interface FormState {
  name: string;
  accountId: string | null;
  payeeId: string | null;
  categoryId: string | null;
  amount: string;
  direction: 'outflow' | 'inflow';
  note: string;
  frequency: RecurringFrequency;
  intervalCount: string;
  nextDate: string;
  endDate: string;
  paused: boolean;
  mode: 'create' | 'track';
  autopay: boolean;
  subscription: boolean;
}

function emptyForm(): FormState {
  return {
    name: '',
    accountId: null,
    payeeId: null,
    categoryId: null,
    amount: '',
    direction: 'outflow',
    note: '',
    frequency: 'MONTHLY',
    intervalCount: '1',
    nextDate: todayKey(),
    endDate: '',
    paused: false,
    mode: 'create',
    autopay: false,
    subscription: false
  };
}

function toForm(rule: RecurringTransaction): FormState {
  return {
    name: rule.name,
    accountId: rule.accountId,
    payeeId: rule.payeeId ?? null,
    categoryId: rule.categoryId ?? null,
    amount: String(Math.abs(rule.amount)),
    direction: rule.amount > 0 ? 'inflow' : 'outflow',
    note: rule.note ?? '',
    frequency: rule.frequency,
    intervalCount: String(rule.intervalCount),
    nextDate: rule.nextDate.slice(0, 10),
    endDate: rule.endDate?.slice(0, 10) ?? '',
    paused: rule.paused,
    mode: rule.mode,
    autopay: rule.autopay,
    subscription: rule.subscription
  };
}

function toDraft(form: FormState): RecurringTransactionDraft {
  const magnitude = Math.abs(evaluateAmount(form.amount) ?? 0);
  return {
    name: form.name.trim(),
    accountId: form.accountId ?? '',
    payeeId: form.payeeId,
    categoryId: form.categoryId,
    amount: form.direction === 'inflow' ? magnitude : -magnitude,
    note: form.note,
    frequency: form.frequency,
    intervalCount: Math.max(1, Math.floor(Number(form.intervalCount)) || 1),
    nextDate: form.nextDate,
    endDate: form.endDate || null,
    paused: form.paused,
    mode: form.direction === 'inflow' ? 'create' : form.mode,
    autopay: form.autopay,
    subscription: form.subscription
  };
}

type Overlay = 'account' | 'payee' | 'category' | 'nextDate' | 'endDate' | null;

function RuleEditor({
  initial,
  editingId,
  onClose
}: {
  initial: FormState;
  editingId: string | null;
  onClose: () => void;
}) {
  const dispatch = useAppDispatch();
  const saving = useAppSelector(selectRecurringSaving);
  const { accountOptions, payeeOptions, categoryOptions } = usePickerOptions();
  const [form, setForm] = useState(initial);
  const [overlay, setOverlay] = useState<Overlay>(null);
  const [keypadOpen, setKeypadOpen] = useState(!editingId);
  const [error, setError] = useState<string | null>(null);
  const update = (patch: Partial<FormState>) => setForm((current) => ({ ...current, ...patch }));

  const amount = evaluateAmount(form.amount);
  const valid = form.name.trim() !== '' && Boolean(form.accountId) && Boolean(form.payeeId) && amount !== null && amount !== 0;
  const nameOf = (options: { id: string; label: string }[], id: string | null) =>
    options.find((option) => option.id === id)?.label;

  const save = async () => {
    const draft = toDraft(form);
    try {
      if (editingId) {
        await dispatch(updateRecurringTransaction({ id: editingId, draft })).unwrap();
      } else {
        await dispatch(createRecurringTransaction(draft)).unwrap();
      }
      onClose();
    } catch (err) {
      setError(errorMessage(err, "Couldn't save the recurring transaction."));
    }
  };

  return (
    <Modal visible transparent statusBarTranslucent navigationBarTranslucent animationType="slide" onRequestClose={onClose}>
      <SheetOverlay
        title={editingId ? 'Edit recurring' : 'New recurring'}
        onClose={onClose}
        size="tall"
        footer={
          <Button disabled={!valid || saving} onPress={() => void save()}>
            {saving ? 'Saving…' : editingId ? 'Save changes' : 'Create'}
          </Button>
        }
      >
        <ScrollView contentContainerStyle={styles.form} keyboardShouldPersistTaps="handled">
          <TextField
            label="Name"
            value={form.name}
            onChangeText={(name) => update({ name })}
            placeholder="Rent, Netflix, Salary…"
            onFocus={() => setKeypadOpen(false)}
          />

          <View style={styles.amountBlock}>
            <AppText variant="label" tone="faint">
              Amount
            </AppText>
            <ChoiceChips options={DIRECTIONS} value={form.direction} onChange={(direction) => update({ direction })} />
            <Pressable
              accessibilityRole="button"
              accessibilityLabel="Amount"
              onPress={() => setKeypadOpen((open) => !open)}
              style={[styles.amountBox, keypadOpen && styles.amountBoxActive]}
            >
              <AppText variant="heading" tone={form.direction === 'inflow' ? 'success' : undefined}>
                {form.direction === 'inflow' ? '+' : '−'}₹
              </AppText>
              <View style={styles.grow}>
                <ExpressionPreview expression={form.amount} />
              </View>
            </Pressable>
            {keypadOpen ? (
              <AmountKeypad
                onKey={(key) => update({ amount: pressKey(form.amount, key) })}
                onDone={() => {
                  if (amount !== null) update({ amount: String(Math.abs(amount)) });
                  setKeypadOpen(false);
                }}
              />
            ) : null}
          </View>

          <PickerField label="Account" value={nameOf(accountOptions, form.accountId)} placeholder="Choose account" onPress={() => setOverlay('account')} />
          <PickerField label="Payee" value={nameOf(payeeOptions, form.payeeId)} placeholder="Choose payee" onPress={() => setOverlay('payee')} />
          <PickerField label="Category" value={nameOf(categoryOptions, form.categoryId)} placeholder="Uncategorized" onPress={() => setOverlay('category')} />

          <View style={styles.repeatBlock}>
            <AppText variant="label" tone="faint">
              Repeats every
            </AppText>
            <View style={styles.repeatRow}>
              <TextField
                value={form.intervalCount}
                onChangeText={(intervalCount) => update({ intervalCount: intervalCount.replace(/\D/g, '') })}
                keyboardType="number-pad"
                accessibilityLabel="Interval"
                style={styles.intervalInput}
                onFocus={() => setKeypadOpen(false)}
              />
              <View style={styles.grow}>
                <ChoiceChips options={FREQUENCIES} value={form.frequency} onChange={(frequency) => update({ frequency })} />
              </View>
            </View>
            <AppText variant="caption" muted>
              {describeSchedule(form.frequency, Math.max(1, Number(form.intervalCount) || 1))}
            </AppText>
          </View>

          <PickerField label="Next date" value={form.nextDate ? formatShortDate(form.nextDate) : null} onPress={() => setOverlay('nextDate')} />
          <View style={styles.endRow}>
            <View style={styles.grow}>
              <PickerField
                label="End date"
                value={form.endDate ? formatShortDate(form.endDate) : null}
                placeholder="Never"
                onPress={() => setOverlay('endDate')}
              />
            </View>
            {form.endDate ? <PillButton label="Clear" onPress={() => update({ endDate: '' })} /> : null}
          </View>

          <TextField
            label="Note"
            value={form.note}
            onChangeText={(note) => update({ note })}
            placeholder="Added to each transaction it creates"
            onFocus={() => setKeypadOpen(false)}
          />

          {form.direction === 'outflow' ? (
            <>
              <View style={styles.repeatBlock}>
                <AppText variant="label" tone="faint">
                  When it's due
                </AppText>
                <ChoiceChips options={MODES} value={form.mode} onChange={(mode) => update({ mode })} />
                <AppText variant="caption" muted>
                  {form.mode === 'track'
                    ? 'Use this when the bank payment already reaches Pennywise. It shows in Upcoming bills and is counted once.'
                    : 'Pennywise adds the transaction itself on that day.'}
                </AppText>
              </View>
              {form.mode === 'track' ? (
                <SwitchRow title="Taken automatically" value={form.autopay} onChange={(autopay) => update({ autopay })} />
              ) : null}
              <SwitchRow title="Subscription" value={form.subscription} onChange={(subscription) => update({ subscription })} />
            </>
          ) : null}

          <SwitchRow
            title="Paused"
            detail="A paused rule creates nothing until you resume it."
            value={form.paused}
            onChange={(paused) => update({ paused })}
          />

          {error ? <ErrorNote>{error}</ErrorNote> : null}
        </ScrollView>
      </SheetOverlay>

      {overlay === 'account' ? (
        <PickerOverlay
          title="Account"
          options={accountOptions}
          selectedId={form.accountId}
          searchPlaceholder="Search accounts"
          onSelect={(id) => {
            if (id) update({ accountId: id });
            setOverlay(null);
          }}
          onClose={() => setOverlay(null)}
        />
      ) : null}
      {overlay === 'payee' ? (
        <PickerOverlay
          title="Payee"
          options={payeeOptions}
          selectedId={form.payeeId}
          searchPlaceholder="Search payees"
          onSelect={(id) => {
            if (id) update({ payeeId: id });
            setOverlay(null);
          }}
          onClose={() => setOverlay(null)}
        />
      ) : null}
      {overlay === 'category' ? (
        <PickerOverlay
          title="Category"
          options={categoryOptions}
          selectedId={form.categoryId}
          searchPlaceholder="Search categories"
          clearLabel="Uncategorized"
          onSelect={(id) => {
            update({ categoryId: id });
            setOverlay(null);
          }}
          onClose={() => setOverlay(null)}
        />
      ) : null}
      {overlay === 'nextDate' || overlay === 'endDate' ? (
        <DatePickerOverlay
          title={overlay === 'nextDate' ? 'Next date' : 'End date'}
          value={(overlay === 'nextDate' ? form.nextDate : form.endDate) || form.nextDate || todayKey()}
          onSelect={(date) => {
            update(overlay === 'nextDate' ? { nextDate: date } : { endDate: date });
            setOverlay(null);
          }}
          onClose={() => setOverlay(null)}
        />
      ) : null}
    </Modal>
  );
}

function RuleRow({
  rule,
  today,
  divider,
  onEdit
}: {
  rule: RecurringTransaction;
  today: string;
  divider: boolean;
  onEdit: () => void;
}) {
  const canEdit = useCanEdit();
  const dispatch = useAppDispatch();
  const due = rule.mode !== 'track' && !rule.paused && rule.nextDate.slice(0, 10) <= today;

  const togglePaused = () =>
    void dispatch(updateRecurringTransaction({ id: rule.id, draft: toDraft({ ...toForm(rule), paused: !rule.paused }) }));

  const confirmDelete = () =>
    Alert.alert(`Delete ${rule.name}?`, 'Transactions it already created stay.', [
      { text: 'Keep', style: 'cancel' },
      { text: 'Delete', style: 'destructive', onPress: () => void dispatch(deleteRecurringTransaction(rule.id)) }
    ]);

  return (
    <Pressable
      disabled={!canEdit}
      onPress={onEdit}
      android_ripple={{ color: colors.surfaceStrong }}
      style={[styles.rule, divider && styles.divider, rule.paused && styles.paused]}
    >
      <View style={styles.ruleTop}>
        <View style={styles.grow}>
          <View style={styles.titleRow}>
            <AppText weight="medium" numberOfLines={1} style={styles.shrink}>
              {rule.name}
            </AppText>
            {rule.paused ? <Badge label="Paused" tone="muted" /> : null}
            {due ? <Badge label="Due" tone="warning" /> : null}
          </View>
          <AppText variant="caption" muted numberOfLines={1}>
            {describeSchedule(rule.frequency, rule.intervalCount)} · next {formatShortDate(rule.nextDate)}
            {rule.endDate ? ` · until ${formatShortDate(rule.endDate)}` : ''}
          </AppText>
          <AppText variant="caption" tone="faint" numberOfLines={1}>
            {[rule.payeeName ?? 'No payee', rule.categoryName ?? 'Uncategorized', rule.accountName, rule.mode === 'track' ? 'waits for the payment' : null].filter(Boolean).join(' · ')}
          </AppText>
        </View>
        <AppText weight="semibold" tabular tone={rule.amount > 0 ? 'success' : undefined}>
          {rule.amount > 0 ? '+' : '−'}
          {formatCurrency(Math.abs(rule.amount))}
        </AppText>
      </View>
      <View style={styles.ruleActions}>
        <EditOnly><CircleButton label={rule.paused ? 'Resume rule' : 'Pause rule'} onPress={togglePaused}>
          {rule.paused ? <Play size={15} color={colors.text} /> : <Pause size={15} color={colors.text} />}
        </CircleButton></EditOnly>
        <EditOnly><CircleButton label="Edit rule" onPress={onEdit}>
          <Pencil size={15} color={colors.text} />
        </CircleButton></EditOnly>
        <EditOnly><CircleButton label="Delete rule" onPress={confirmDelete}>
          <Trash2 size={15} color={colors.danger} />
        </CircleButton></EditOnly>
      </View>
    </Pressable>
  );
}

function Badge({ label, tone }: { label: string; tone: 'muted' | 'warning' }) {
  return (
    <View style={[styles.badge, tone === 'warning' ? styles.badgeWarning : styles.badgeMuted]}>
      <AppText variant="caption" weight="semibold" style={tone === 'warning' ? styles.badgeWarningText : undefined} muted={tone === 'muted'}>
        {label}
      </AppText>
    </View>
  );
}

/** Settings → Recurring: scheduled transactions the API creates when they come due. */
export function RecurringScreen() {
  const dispatch = useAppDispatch();
  const budgetId = useAppSelector((state) => state.budgets.selectedBudget?.id);
  const rules = useAppSelector(selectRecurringRules);
  const loading = useAppSelector(selectRecurringLoading);
  const error = useAppSelector(selectRecurringError);
  const lastRun = useAppSelector(selectRecurringLastRun);
  const [editor, setEditor] = useState<{ form: FormState; id: string | null } | null>(null);
  const [filter, setFilter] = useState<'all' | 'subscriptions'>('all');
  const [running, setRunning] = useState(false);
  const [refreshing, setRefreshing] = useState(false);

  useEffect(() => {
    if (budgetId) void dispatch(fetchRecurringTransactions());
  }, [dispatch, budgetId]);

  const today = todayKey();
  const dueCount = useMemo(
    () => rules.filter((rule) => rule.mode !== 'track' && !rule.paused && rule.nextDate.slice(0, 10) <= today).length,
    [rules, today]
  );
  const sorted = useMemo(
    () =>
      rules
        .filter((rule) => filter === 'all' || rule.subscription)
        .sort((a, b) => a.nextDate.localeCompare(b.nextDate)),
    [rules, filter]
  );

  const runDue = async () => {
    setRunning(true);
    await dispatch(runRecurringTransactions());
    setRunning(false);
  };

  const refresh = async () => {
    setRefreshing(true);
    await dispatch(fetchRecurringTransactions());
    setRefreshing(false);
  };

  return (
    <Screen
      style={styles.screen}
      refreshControl={<RefreshControl refreshing={refreshing} onRefresh={() => void refresh()} tintColor={colors.primary} />}
    >
      <StackHeader
        title="Recurring"
        subtitle="Payments that repeat"
        right={
          <EditOnly><CircleButton label="New recurring transaction" size={38} onPress={() => setEditor({ form: emptyForm(), id: null })}>
            <Plus size={18} color={colors.text} />
          </CircleButton></EditOnly>
        }
      />

      <Card style={styles.runCard}>
        <View style={styles.grow}>
          <AppText weight="medium">{dueCount > 0 ? `${dueCount} due now` : 'Nothing due'}</AppText>
          <AppText variant="caption" muted>
            {lastRun
              ? `Last run created ${lastRun.created} transaction${lastRun.created === 1 ? '' : 's'}${lastRun.skipped > 0 ? ` · ${lastRun.skipped} skipped` : ''}`
              : 'Due rules also run on their own every day.'}
          </AppText>
        </View>
        <EditOnly><PillButton label={running ? 'Running…' : 'Run due'} tone="primary" disabled={running} onPress={() => void runDue()} /></EditOnly>
      </Card>

      {lastRun?.failures?.map(({ ruleId, name, reason }) => (
        <ErrorNote key={ruleId}>{name} — {reason}</ErrorNote>
      ))}
      {error ? <ErrorNote>{error}</ErrorNote> : null}

      {rules.some((rule) => rule.subscription) ? (
        <ChoiceChips
          options={[
            { value: 'all', label: 'All' },
            { value: 'subscriptions', label: 'Subscriptions' }
          ]}
          value={filter}
          onChange={setFilter}
        />
      ) : null}

      {loading === LoadingState.PENDING && rules.length === 0 ? (
        <Card>
          <AppText variant="caption" muted>
            Loading…
          </AppText>
        </Card>
      ) : rules.length === 0 ? (
        <EmptyState
          icon={<Repeat size={24} color={colors.primary} />}
          title="No recurring transactions"
          body="Create one for rent, salary or a subscription with the + button."
        />
      ) : (
        <Card style={styles.listCard}>
          {sorted.map((rule, index) => (
            <RuleRow
              key={rule.id}
              rule={rule}
              today={today}
              divider={index > 0}
              onEdit={() => setEditor({ form: toForm(rule), id: rule.id })}
            />
          ))}
        </Card>
      )}

      {editor ? (
        <EditOnly><RuleEditor key={editor.id ?? 'new'} initial={editor.form} editingId={editor.id} onClose={() => setEditor(null)} /></EditOnly>
      ) : null}
    </Screen>
  );
}

const styles = StyleSheet.create({
  screen: {
    gap: spacing.lg
  },
  grow: {
    flex: 1,
    minWidth: 0
  },
  shrink: {
    flexShrink: 1
  },
  runCard: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md
  },
  listCard: {
    paddingVertical: spacing.xs
  },
  rule: {
    gap: spacing.sm,
    paddingVertical: spacing.md
  },
  paused: {
    opacity: 0.6
  },
  divider: {
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: colors.border
  },
  ruleTop: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: spacing.md
  },
  titleRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm
  },
  ruleActions: {
    flexDirection: 'row',
    justifyContent: 'flex-end',
    gap: spacing.sm
  },
  badge: {
    paddingHorizontal: spacing.sm,
    paddingVertical: 1,
    borderRadius: radii.full
  },
  badgeMuted: {
    backgroundColor: colors.surfaceStrong
  },
  badgeWarning: {
    backgroundColor: colors.warningMuted
  },
  badgeWarningText: {
    color: colors.warning
  },
  form: {
    gap: spacing.lg,
    paddingBottom: spacing.lg
  },
  amountBlock: {
    gap: spacing.sm
  },
  amountBox: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    minHeight: 52,
    paddingHorizontal: spacing.lg,
    borderRadius: radii.md,
    backgroundColor: colors.surfaceStrong
  },
  amountBoxActive: {
    borderWidth: 1,
    borderColor: colors.primary
  },
  repeatBlock: {
    gap: spacing.sm
  },
  repeatRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm
  },
  intervalInput: {
    width: 56,
    textAlign: 'center'
  },
  endRow: {
    flexDirection: 'row',
    alignItems: 'flex-end',
    gap: spacing.sm
  }
});

import { EditOnly } from '../../sharing/EditOnly';
import { useEffect, useMemo, useState } from 'react';
import {
  ArrowsClockwiseIcon,
  PauseIcon,
  PencilSimpleIcon,
  PlayIcon,
  PlusIcon,
  TrashIcon,
  XIcon,
} from '@phosphor-icons/react';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { LoadingState, errorText } from '@/utils';
import { getLocaleDate, getTodaysDate } from '@/utils/date.utils';
import { AccountDropdown } from '@/features/accounts/components/AccountDropdown';
import { PayeeDropdown } from '@/features/payees/components/PayeeDropdown';
import { CategoryDropdown } from '@/features/category/components/CategoryDropdown';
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
  updateRecurringTransaction,
} from '../store/recurringSlice';
import {
  describeSchedule,
  type RecurringFrequency,
  type RecurringTransaction,
  type RecurringTransactionDraft,
} from '../types/recurring.types';
import { Button, Chip, ChipGroup, Input, Pill, Segmented, Select } from '@/components/common';
import styles from './Recurring.module.css';
import { formatAmount } from '@/utils/format';

const FREQUENCIES: { value: RecurringFrequency; label: string }[] = [
  { value: 'DAILY', label: 'Daily' },
  { value: 'WEEKLY', label: 'Weekly' },
  { value: 'MONTHLY', label: 'Monthly' },
  { value: 'YEARLY', label: 'Yearly' },
];

interface FormState {
  name: string;
  accountId: string;
  accountName: string;
  payeeId: string;
  payeeName: string;
  categoryId: string;
  categoryName: string;
  amount: string;
  isInflow: boolean;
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

const EMPTY_FORM: FormState = {
  name: '',
  accountId: '',
  accountName: '',
  payeeId: '',
  payeeName: '',
  categoryId: '',
  categoryName: '',
  amount: '',
  isInflow: false,
  note: '',
  frequency: 'MONTHLY',
  intervalCount: '1',
  nextDate: '',
  endDate: '',
  paused: false,
  mode: 'create',
  autopay: false,
  subscription: false,
};

function toForm(rule: RecurringTransaction): FormState {
  return {
    name: rule.name,
    accountId: rule.accountId,
    accountName: rule.accountName ?? '',
    payeeId: rule.payeeId ?? '',
    payeeName: rule.payeeName ?? '',
    categoryId: rule.categoryId ?? '',
    categoryName: rule.categoryName ?? '',
    amount: String(Math.abs(rule.amount)),
    isInflow: rule.amount > 0,
    note: rule.note ?? '',
    frequency: rule.frequency,
    intervalCount: String(rule.intervalCount),
    nextDate: rule.nextDate,
    endDate: rule.endDate ?? '',
    paused: rule.paused,
    mode: rule.mode,
    autopay: rule.autopay,
    subscription: rule.subscription,
  };
}

function toDraft(form: FormState): RecurringTransactionDraft {
  const magnitude = Math.abs(Number(form.amount) || 0);
  return {
    name: form.name.trim(),
    accountId: form.accountId,
    payeeId: form.payeeId || null,
    categoryId: form.categoryId || null,
    amount: form.isInflow ? magnitude : -magnitude,
    note: form.note,
    frequency: form.frequency,
    intervalCount: Math.max(1, Number(form.intervalCount) || 1),
    nextDate: form.nextDate,
    endDate: form.endDate || null,
    paused: form.paused,
    mode: form.isInflow ? 'create' : form.mode,
    autopay: form.autopay,
    subscription: form.subscription,
  };
}

function RuleForm({
  form,
  setForm,
  onSubmit,
  onCancel,
  saving,
  isEditing,
}: {
  form: FormState;
  setForm: (form: FormState) => void;
  onSubmit: () => void;
  onCancel: () => void;
  saving: boolean;
  isEditing: boolean;
}) {
  const update = (patch: Partial<FormState>) => setForm({ ...form, ...patch });
  const isValid =
    form.name.trim() !== '' && form.accountId !== '' && form.payeeId !== '' && Number(form.amount) > 0;

  return (
    <div className={styles.formCard}>
      <div className={styles.formHeader}>
        <h2>{isEditing ? 'Edit recurring transaction' : 'New recurring transaction'}</h2>
        <Button variant="ghost" size="sm" iconOnly onClick={onCancel} aria-label="Close form">
          <XIcon size={18} />
        </Button>
      </div>

      <div className={styles.formGrid}>
        <label className={styles.field}>
          <span className={styles.fieldLabel}>Name</span>
          <Input
            placeholder="Rent, Netflix, Salary…"
            value={form.name}
            onChange={(e) => update({ name: e.target.value })}
            aria-label="Name"
          />
        </label>

        <div className={styles.field}>
          <span className={styles.fieldLabel}>Amount</span>
          <div className={styles.amountRow}>
            <Segmented
              label="Direction"
              value={form.isInflow ? 'in' : 'out'}
              onChange={(value) => update({ isInflow: value === 'in' })}
              options={[
                { value: 'out', label: 'Outflow' },
                { value: 'in', label: 'Inflow' },
              ]}
            />
            <Input
              type="number"
              min="0"
              placeholder="0"
              value={form.amount}
              onChange={(e) => update({ amount: e.target.value })}
              aria-label="Amount"
            />
          </div>
        </div>

        <div className={styles.field}>
          <span className={styles.fieldLabel}>Account</span>
          <AccountDropdown
            value={form.accountName}
            variant="form"
            onClick={(id, name) => update({ accountId: id, accountName: name })}
          />
        </div>

        <div className={styles.field}>
          <span className={styles.fieldLabel}>Payee</span>
          <PayeeDropdown
            value={form.payeeName}
            variant="form"
            onClick={(id, name) => update({ payeeId: id, payeeName: name })}
          />
        </div>

        <div className={styles.field}>
          <span className={styles.fieldLabel}>Category</span>
          <CategoryDropdown
            value={form.categoryName}
            variant="form"
            onClick={(id, name) => update({ categoryId: id, categoryName: name })}
          />
        </div>

        <div className={styles.field}>
          <span className={styles.fieldLabel}>Repeats</span>
          <div className={styles.repeatRow}>
            <span className={styles.everyLabel}>Every</span>
            <Input
              className={styles.intervalInput}
              type="number"
              min="1"
              value={form.intervalCount}
              onChange={(e) => update({ intervalCount: e.target.value })}
              aria-label="Interval"
            />
            <Select
              value={form.frequency}
              onChange={(e) => update({ frequency: e.target.value as RecurringFrequency })}
              aria-label="Frequency">
              {FREQUENCIES.map((f) => (
                <option key={f.value} value={f.value}>
                  {f.label}
                </option>
              ))}
            </Select>
          </div>
        </div>

        <label className={styles.field}>
          <span className={styles.fieldLabel}>Next date</span>
          <Input
            type="date"
            value={form.nextDate}
            onChange={(e) => update({ nextDate: e.target.value })}
            aria-label="Next date"
          />
        </label>

        <label className={styles.field}>
          <span className={styles.fieldLabel}>End date (optional)</span>
          <Input
            type="date"
            value={form.endDate}
            min={form.nextDate}
            onChange={(e) => update({ endDate: e.target.value })}
            aria-label="End date"
          />
        </label>

        {!form.isInflow && (
          <div className={styles.fieldWide}>
            <span className={styles.fieldLabel}>When it's due</span>
            <Segmented
              label="When it's due"
              value={form.mode}
              onChange={(mode) => update({ mode })}
              options={[
                { value: 'create', label: 'Add the transaction' },
                { value: 'track', label: 'Wait for the payment' },
              ]}
            />
            <span className={styles.ruleMeta}>
              {form.mode === 'track'
                ? 'Use this when the bank payment already reaches Pennywise. It shows in Upcoming bills and is counted once.'
                : 'Pennywise adds the transaction itself on that day.'}
            </span>
            {form.mode === 'track' && (
              <label className={styles.checkRow}>
                <input type="checkbox" checked={form.autopay} onChange={(e) => update({ autopay: e.target.checked })} />
                Taken automatically
              </label>
            )}
            <label className={styles.checkRow}>
              <input
                type="checkbox"
                checked={form.subscription}
                onChange={(e) => update({ subscription: e.target.checked })}
              />
              Subscription
            </label>
          </div>
        )}

        <label className={styles.fieldWide}>
          <span className={styles.fieldLabel}>Note</span>
          <Input
            placeholder="Added to each generated transaction"
            value={form.note}
            onChange={(e) => update({ note: e.target.value })}
            aria-label="Note"
          />
        </label>
      </div>

      <div className={styles.formActions}>
        <Button variant="secondary" onClick={onCancel}>
          Cancel
        </Button>
        <Button variant="primary" onClick={onSubmit} disabled={!isValid || saving}>
          {saving ? 'Saving…' : isEditing ? 'Save changes' : 'Create'}
        </Button>
      </div>
    </div>
  );
}

export default function Recurring() {
  const dispatch = useAppDispatch();
  const rules = useAppSelector(selectRecurringRules);
  const loading = useAppSelector(selectRecurringLoading);
  const saving = useAppSelector(selectRecurringSaving);
  const error = useAppSelector(selectRecurringError);
  const lastRun = useAppSelector(selectRecurringLastRun);

  const [form, setForm] = useState<FormState | null>(null);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [onlySubscriptions, setOnlySubscriptions] = useState(false);
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);

  useEffect(() => {
    if (loading === LoadingState.IDLE) {
      dispatch(fetchRecurringTransactions());
    }
  }, [dispatch, loading]);

  const today = getTodaysDate();
  const dueCount = useMemo(
    () => rules.filter((rule) => rule.mode !== 'track' && !rule.paused && rule.nextDate <= today).length,
    [rules, today],
  );

  const handleSubmit = async () => {
    if (!form) return;
    const draft = toDraft(form);
    try {
      if (editingId) {
        await dispatch(updateRecurringTransaction({ id: editingId, draft })).unwrap();
      } else {
        await dispatch(createRecurringTransaction(draft)).unwrap();
      }
    } catch {
      // The slice's error shows above the list; the form stays open with what was typed.
      return;
    }
    setForm(null);
    setEditingId(null);
  };

  const startEdit = (rule: RecurringTransaction) => {
    setEditingId(rule.id);
    setForm(toForm(rule));
  };

  const togglePaused = (rule: RecurringTransaction) => {
    const draft = toDraft({ ...toForm(rule), paused: !rule.paused });
    dispatch(updateRecurringTransaction({ id: rule.id, draft }));
  };

  return (
    <div className={styles.container}>
      <div className={styles.header}>
        <div>
          <h2>Recurring transactions</h2>
          <p className={styles.subtitle}>
            Payments that repeat. Pennywise adds the transaction when it's due, or waits for the bank's.
          </p>
        </div>
        <div className={styles.headerActions}>
          <EditOnly><Button
            variant="secondary"
            onClick={() => dispatch(runRecurringTransactions())}
            title="Create everything that is due right now">
            <ArrowsClockwiseIcon size={16} />
            Run due{dueCount > 0 ? ` (${dueCount})` : ''}
          </Button></EditOnly>
          <EditOnly><Button
            variant="primary"
            onClick={() => {
              setEditingId(null);
              setForm({ ...EMPTY_FORM, nextDate: getTodaysDate() });
            }}>
            <PlusIcon size={16} />
            New
          </Button></EditOnly>
        </div>
      </div>

      {error && <div className={styles.error}>{errorText(error)}</div>}
      {lastRun && (
        <div role="status" className={lastRun.skipped ? styles.error : styles.runResult}>
          Created {lastRun.created} transaction{lastRun.created === 1 ? '' : 's'}
          {lastRun.skipped > 0 ? ` · ${lastRun.skipped} rule(s) skipped` : ''}
          {lastRun.failures?.map(({ ruleId, name, reason }) => (
            <div key={ruleId}>{name} — {reason}</div>
          ))}
        </div>
      )}

      {form && (
        <EditOnly><RuleForm
          form={form}
          setForm={setForm}
          onSubmit={handleSubmit}
          onCancel={() => {
            setForm(null);
            setEditingId(null);
          }}
          saving={saving}
          isEditing={editingId !== null}
        /></EditOnly>
      )}

      {loading === LoadingState.PENDING && rules.length === 0 ? (
        <div className={styles.emptyState}>Loading…</div>
      ) : rules.length === 0 ? (
        <div className={styles.emptyState}>
          No recurring transactions yet. Create one for rent, salary, or a subscription.
        </div>
      ) : (
        <>
        {rules.some((rule) => rule.subscription) && (
          <ChipGroup aria-label="Filter">
            <Chip active={!onlySubscriptions} onClick={() => setOnlySubscriptions(false)}>All</Chip>
            <Chip
              active={onlySubscriptions}
              count={rules.filter((rule) => rule.subscription).length}
              onClick={() => setOnlySubscriptions(true)}>
              Subscriptions
            </Chip>
          </ChipGroup>
        )}
        <ul className={styles.ruleList}>
          {rules.filter((rule) => !onlySubscriptions || rule.subscription).map((rule) => {
            const isDue = rule.mode !== 'track' && !rule.paused && rule.nextDate <= today;
            return (
              <li key={rule.id} className={rule.paused ? styles.ruleCardPaused : styles.ruleCard}>
                <div className={styles.ruleMain}>
                  <div className={styles.ruleTitleRow}>
                    <span className={styles.ruleName}>{rule.name}</span>
                    {rule.paused && (
                      <Pill size="sm" caps>
                        Paused
                      </Pill>
                    )}
                    {isDue && (
                      <Pill tone="warning" size="sm" caps>
                        Due
                      </Pill>
                    )}
                  </div>
                  <div className={styles.ruleMeta}>
                    {describeSchedule(rule.frequency, rule.intervalCount)}
                    {' · next '}
                    {getLocaleDate(rule.nextDate, { month: 'short', day: 'numeric', year: 'numeric' })}
                    {rule.endDate ? ` · until ${getLocaleDate(rule.endDate, { month: 'short', day: 'numeric', year: 'numeric' })}` : ''}
                  </div>
                  <div className={styles.ruleMeta}>
                    {rule.payeeName ?? 'No payee'}
                    {' · '}
                    {rule.categoryName ?? 'Uncategorized'}
                    {' · '}
                    {rule.accountName}
                    {rule.mode === 'track' && ' · waits for the payment'}
                  </div>
                </div>

                <div className={styles.ruleRight}>
                  <span className={rule.amount > 0 ? styles.amountInflow : styles.amountOutflow}>
                    {rule.amount > 0 ? '+' : '−'}
                    {formatAmount(Math.abs(rule.amount))}
                  </span>
                  <div className={styles.ruleActions}>
                    {confirmDeleteId === rule.id ? (
                      <>
                        <EditOnly><Button
                          variant="danger"
                          size="sm"
                          onClick={() => {
                            dispatch(deleteRecurringTransaction(rule.id));
                            setConfirmDeleteId(null);
                          }}>
                          Delete?
                        </Button></EditOnly>
                        <Button
                          variant="ghost"
                          size="sm"
                          iconOnly
                          onClick={() => setConfirmDeleteId(null)}
                          aria-label="Cancel delete">
                          <XIcon size={16} />
                        </Button>
                      </>
                    ) : (
                      <>
                        <EditOnly><Button
                          variant="ghost"
                          size="sm"
                          iconOnly
                          onClick={() => togglePaused(rule)}
                          title={rule.paused ? 'Resume' : 'Pause'}
                          aria-label={rule.paused ? 'Resume rule' : 'Pause rule'}>
                          {rule.paused ? <PlayIcon size={16} /> : <PauseIcon size={16} />}
                        </Button></EditOnly>
                        <EditOnly><Button
                          variant="ghost"
                          size="sm"
                          iconOnly
                          onClick={() => startEdit(rule)}
                          title="Edit"
                          aria-label="Edit rule">
                          <PencilSimpleIcon size={16} />
                        </Button></EditOnly>
                        <EditOnly><Button
                          variant="ghost"
                          size="sm"
                          iconOnly
                          onClick={() => setConfirmDeleteId(rule.id)}
                          title="Delete"
                          aria-label="Delete rule">
                          <TrashIcon size={16} />
                        </Button></EditOnly>
                      </>
                    )}
                  </div>
                </div>
              </li>
            );
          })}
        </ul>
        </>
      )}
    </div>
  );
}

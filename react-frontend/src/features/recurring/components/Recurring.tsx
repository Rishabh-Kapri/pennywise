import { SettingsEmpty } from '@/features/settings/components/SettingsEmpty';
import { SettingsTitle } from '@/features/settings/components/SettingsTitle';
import { EditOnly } from '@/features/sharing/EditOnly';
import { useEffect, useState } from 'react';
import { ArrowsClockwiseIcon, PlusIcon } from '@phosphor-icons/react';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { Button, Chip, ChipGroup } from '@/components/common';
import { LoadingState, errorText } from '@/utils';
import { getTodaysDate } from '@/utils/date.utils';
import { EMPTY_FORM, isDue, toDraft, toForm, type RuleForm } from '../ruleForm';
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
import type { RecurringTransaction } from '../types/recurring.types';
import { RecurringForm } from './RecurringForm';
import { RecurringRule } from './RecurringRule';
import styles from './Recurring.module.css';

export default function Recurring() {
  const dispatch = useAppDispatch();
  const rules = useAppSelector(selectRecurringRules);
  const loading = useAppSelector(selectRecurringLoading);
  const saving = useAppSelector(selectRecurringSaving);
  const error = useAppSelector(selectRecurringError);
  const lastRun = useAppSelector(selectRecurringLastRun);

  const [form, setForm] = useState<RuleForm | null>(null);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [onlySubscriptions, setOnlySubscriptions] = useState(false);
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);

  useEffect(() => {
    if (loading === LoadingState.IDLE) {
      dispatch(fetchRecurringTransactions());
    }
  }, [dispatch, loading]);

  // The filter chips go with the last subscription, so go back to All with them.
  const subscriptionCount = rules.filter((rule) => rule.subscription).length;
  if (onlySubscriptions && subscriptionCount === 0) setOnlySubscriptions(false);

  const today = getTodaysDate();
  const dueCount = rules.filter((rule) => isDue(rule, today)).length;

  const closeForm = () => {
    setForm(null);
    setEditingId(null);
  };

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
    closeForm();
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
          <SettingsTitle icon={ArrowsClockwiseIcon}>Recurring transactions</SettingsTitle>
          <p className={styles.subtitle}>
            Payments that repeat. Pennywise adds the transaction when it's due, or waits for the bank's.
          </p>
        </div>
        <EditOnly><div className={styles.headerActions}>
          <Button
            variant="secondary"
            onClick={() => dispatch(runRecurringTransactions())}
            title="Create everything that is due right now">
            <ArrowsClockwiseIcon size={16} />
            Run due{dueCount > 0 ? ` (${dueCount})` : ''}
          </Button>
          <Button
            variant="primary"
            onClick={() => {
              setEditingId(null);
              setForm({ ...EMPTY_FORM, nextDate: getTodaysDate() });
            }}>
            <PlusIcon size={16} />
            New
          </Button>
        </div></EditOnly>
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
        <EditOnly><RecurringForm
          form={form}
          onChange={setForm}
          onSubmit={handleSubmit}
          onCancel={closeForm}
          saving={saving}
          isEditing={editingId !== null}
        /></EditOnly>
      )}

      {loading === LoadingState.PENDING && rules.length === 0 ? (
        <div role="status" className={styles.emptyState}>Loading…</div>
      ) : rules.length === 0 ? (
        !error && !form && (
          <SettingsEmpty icon={ArrowsClockwiseIcon} title="No recurring transactions yet">
            <EditOnly>Create one for rent, salary, or a subscription.</EditOnly>
          </SettingsEmpty>
        )
      ) : (
        <>
        {subscriptionCount > 0 && (
          <ChipGroup aria-label="Filter">
            <Chip active={!onlySubscriptions} onClick={() => setOnlySubscriptions(false)}>All</Chip>
            <Chip
              active={onlySubscriptions}
              count={subscriptionCount}
              onClick={() => setOnlySubscriptions(true)}>
              Subscriptions
            </Chip>
          </ChipGroup>
        )}
        <ul className={styles.ruleList}>
          {rules
            .filter((rule) => !onlySubscriptions || rule.subscription)
            .map((rule) => (
              <RecurringRule
                key={rule.id}
                rule={rule}
                isDue={isDue(rule, today)}
                isConfirmingDelete={confirmDeleteId === rule.id}
                onConfirmDelete={(asking) => setConfirmDeleteId(asking ? rule.id : null)}
                onDelete={() => {
                  dispatch(deleteRecurringTransaction(rule.id));
                  setConfirmDeleteId(null);
                }}
                onTogglePaused={() => togglePaused(rule)}
                onEdit={() => startEdit(rule)}
              />
            ))}
        </ul>
        </>
      )}
    </div>
  );
}

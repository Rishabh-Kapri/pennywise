import { XIcon } from '@phosphor-icons/react';
import { Button, IconButton, Input, Options, Segmented, Select } from '@/components/common';
import { AccountDropdown } from '@/features/accounts/components/AccountDropdown';
import { CategoryDropdown } from '@/features/category/components/CategoryDropdown';
import { PayeeDropdown } from '@/features/payees/components/PayeeDropdown';
import type { RuleForm } from '../ruleForm';
import type { RecurringFrequency } from '../types/recurring.types';
import styles from './RecurringForm.module.css';

const FREQUENCIES: { value: RecurringFrequency; label: string }[] = [
  { value: 'DAILY', label: 'Daily' },
  { value: 'WEEKLY', label: 'Weekly' },
  { value: 'MONTHLY', label: 'Monthly' },
  { value: 'YEARLY', label: 'Yearly' },
];

export function RecurringForm({
  form,
  onChange,
  onSubmit,
  onCancel,
  saving,
  isEditing,
}: {
  form: RuleForm;
  onChange: (form: RuleForm) => void;
  onSubmit: () => void;
  onCancel: () => void;
  saving: boolean;
  isEditing: boolean;
}) {
  const update = (patch: Partial<RuleForm>) => onChange({ ...form, ...patch });
  const isValid =
    form.name.trim() !== '' && form.accountId !== '' && form.payeeId !== '' && Number(form.amount) > 0;

  return (
    <div className={styles.formCard}>
      <div className={styles.formHeader}>
        <h2>{isEditing ? 'Edit recurring transaction' : 'New recurring transaction'}</h2>
        <IconButton label="Close form" size="sm" icon={<XIcon size={18} />} onClick={onCancel} />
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
              <Options items={FREQUENCIES} />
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
            <span className={styles.hint}>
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

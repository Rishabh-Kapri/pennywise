import type { RecurringFrequency, RecurringTransaction, RecurringTransactionDraft } from './types/recurring.types';

export interface RuleForm {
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

export const EMPTY_FORM: RuleForm = {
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

/** A stored rule in the form, and the form as the API wants it. */
export function toForm(rule: RecurringTransaction): RuleForm {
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

/** Past its last payment: the end date itself still counts. */
export function isFinished(rule: RecurringTransaction): boolean {
  return !!rule.endDate && rule.nextDate > rule.endDate;
}

/** A rule that adds its own transaction and whose date has come. */
export function isDue(rule: RecurringTransaction, today: string): boolean {
  return rule.mode !== 'track' && !rule.paused && !isFinished(rule) && rule.nextDate <= today;
}

export function toDraft(form: RuleForm): RecurringTransactionDraft {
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

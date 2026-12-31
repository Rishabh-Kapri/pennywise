import { todayKey } from '../../utils/date';
import { evaluateAmount } from '../../utils/expression';
import type { RecurringFrequency, RecurringTransaction, RecurringTransactionDraft } from './types';

export interface RuleForm {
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

export function emptyForm(): RuleForm {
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

export function toForm(rule: RecurringTransaction): RuleForm {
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

export function toDraft(form: RuleForm): RecurringTransactionDraft {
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

/** Past its last payment: the end date itself still counts. */
export function isFinished(rule: RecurringTransaction) {
  return Boolean(rule.endDate) && rule.nextDate.slice(0, 10) > rule.endDate!.slice(0, 10);
}

/** A rule that adds its own transaction and whose date has come. */
export function isDue(rule: RecurringTransaction, today: string) {
  return rule.mode !== 'track' && !rule.paused && !isFinished(rule) && rule.nextDate.slice(0, 10) <= today;
}

export type FormPatch = (patch: Partial<RuleForm>) => void;

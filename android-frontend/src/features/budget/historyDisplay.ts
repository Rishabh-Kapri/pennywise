import { formatCurrency, formatDayMonthYear, formatMonthShort } from '../../utils/date';
import { describeParts, type CategoryPart } from '../transactions/split';

export const money = (value: number) => {
  const minor = Math.round(value * 100);
  const fraction = Math.abs(minor) % 100;
  return (
    (minor < 0 ? '−' : '') +
    formatCurrency(Math.floor(Math.abs(minor) / 100)) +
    (fraction ? '.' + String(fraction).padStart(2, '0') : '')
  );
};

type Delta = { type: 'increment'; delta: number; result: number } | { type: 'set'; from: unknown; to: unknown };
export type Change = { label: string; fields: Record<string, Delta> };
export interface Detail {
  label: string;
  fields: string[];
}

function readable(key: string) {
  const text = key
    .toLowerCase()
    .replace(/_ids?$/, '')
    .replace(/_/g, ' ');
  return text.charAt(0).toUpperCase() + text.slice(1);
}

export function changeDetails(change: Change, names: Map<string, string>, undo = false): Detail {
  const label = change.label.replace(
    / · (\d{4}-\d\d(?:-\d\d)?)$/,
    (_, date: string) => ' · ' + (date.length === 7 ? formatMonthShort(date) : formatDayMonthYear(date)),
  );
  const fields: string[] = [];
  for (const [key, delta] of Object.entries(change.fields)) {
    if (delta.type === 'increment') {
      fields.push('Assigned ' + money(delta.result - delta.delta) + ' → ' + money(delta.result));
      continue;
    }
    const display = (value: unknown): string => {
      if (value == null || value === '') return '';
      if (key === 'category_parts') return describeParts(value as CategoryPart[], (id) => names.get(id));
      if (Array.isArray(value)) return value.map((id) => names.get(id) ?? String(id).slice(0, 8)).join(', ');
      if (key.endsWith('_id')) return names.get(String(value)) ?? String(value).slice(0, 8);
      if (typeof value === 'number' && ['amount', 'budgeted', 'value', 'matched', 'refused'].includes(key)) return money(value);
      if (typeof value === 'boolean') return value ? 'Yes' : 'No';
      if (key === 'date') return formatDayMonthYear(String(value));
      return String(value);
    };
    const before = display(delta.from);
    const after = display(delta.to);
    const field = key === 'budgeted' ? 'Assigned' : key === 'tag_ids' ? 'Tags' : key === 'category_parts' ? 'Split' : readable(key);
    if (!undo && !before && !after) continue;
    if (key === 'past_entries') {
      const count = Number(delta.to);
      fields.push(count.toLocaleString('en-IN') + (count === 1 ? ' past entry updated' : ' past entries updated'));
    } else if (key === 'deleted') {
      if (undo) fields.push(delta.to ? 'Remove transaction' : 'Restore transaction');
      else if (delta.to || delta.from) fields.push(delta.to ? 'Transaction removed' : 'Transaction restored');
    } else if (key === 'owners' && !before && after) {
      fields.push('Assigned to ' + after);
    } else if (!after) {
      fields.push(undo ? 'Clear ' + field.toLowerCase() : field + ' removed · ' + before);
    } else if (!before && key === 'note' && !undo) {
      fields.push('Added note “' + after + '”');
    } else {
      fields.push(field + ' · ' + (before ? before + ' → ' : '') + after);
    }
  }
  return { label, fields };
}

const actions: Record<string, string> = {
  SET_ACCOUNT_OWNERS: 'Account ownership updated',
  DELETE_ACCOUNT: 'Account deleted',
  UPDATE_TRANSACTION: 'Transaction edited',
  CREATE_TRANSACTION: 'Transaction added',
  DELETE_TRANSACTION: 'Transaction deleted',
  MOVE_MONEY: 'Money moved',
  SET_LOAN_TERMS: 'Loan rate or EMI changed',
  LINK_LOANS: 'Loans linked',
  ALLOCATE_LOAN_PAYMENT: 'Loan payment split',
  SET_LOAN_PREPAYMENT: 'Loan prepayment saved',
  REMOVE_LOAN_PREPAYMENT: 'Loan prepayment removed',
  UNLINK_LOANS: 'Loans unlinked',
  SETTLE_LOAN: 'Loan settled',
  REOPEN_LOAN: 'Loan reopened',
  SAVE_EMI: 'Card EMI saved',
  REMOVE_EMI: 'Card EMI removed',
  SET_EMI_CREDIT: 'Card EMI credit changed',
  SET_EMI_INSTALMENT: 'Card EMI instalment changed',
  ADD_GOAL: 'Goal added',
  UPDATE_GOAL: 'Goal changed',
  DELETE_GOAL: 'Goal removed',
  APPLY_GOAL: 'Goal targets set',
  ADD_BILL: 'Bill added',
  UPDATE_BILL: 'Bill updated',
  MATCH_BILL: 'Bill matched to a payment',
  UNMATCH_BILL: 'Bill payment unlinked',
  CONFIRM_CARD_DUE: 'Card statement updated',
  EXPECT_PAYMENT: 'Expected money added',
  UPDATE_EXPECTED_PAYMENT: 'Expected money changed',
  REMOVE_EXPECTED_PAYMENT: 'Expected money removed',
  MATCH_EXPECTED_PAYMENT: 'Expected money matched',
  UNMATCH_EXPECTED_PAYMENT: 'Expected money unlinked',
  UNDO_EXPECTED_ANSWER: 'Answer about expected money undone',
  REFUSE_EXPECTED_PAYMENT: 'Credit ruled out',
  SET_ASSET_VALUE: 'Asset value updated',
  SET_LOAN_CHECK: 'Lender balance updated',
  LINK_TRANSFER: 'Transfer linked',
  SET_ATTRIBUTION: 'Attribution changed',
  UPDATE_STATUS: 'Status updated',
  UPDATE_LOCATION: 'Location updated',
  BULK_APPROVE: 'Transactions approved',
  BULK_DELETE: 'Transactions deleted',
  UNDO: 'Undo applied',
};

export function summarize(kind: string, details: Detail[]) {
  const action = actions[kind] ?? readable(kind);
  const first = details[0];
  if (!first) return { title: action, summary: '', action };
  if (kind === 'SET_ACCOUNT_OWNERS') {
    const owner = first.fields[0];
    const shared = owner?.startsWith('Assigned to ') && details.every((row) => row.fields[0] === owner);
    return {
      title: details.length === 1 ? first.label : action,
      summary:
        details.length === 1 ? owner || action : details.length + ' accounts' + (shared ? ' · ' + owner : ''),
      action,
    };
  }
  if (details.length > 1) {
    const noun = kind.includes('TRANSACTION') || kind.startsWith('BULK_') ? 'transactions' : 'changes';
    return {
      title: action,
      summary: details.length + ' ' + noun + ' · ' + first.label + ' +' + (details.length - 1),
      action,
    };
  }
  const field = first.fields[0];
  const summary =
    kind === 'UPDATE_TRANSACTION' && field
      ? field + (first.fields.length > 1 ? ' +' + (first.fields.length - 1) : '')
      : action + (field ? ' · ' + field : '');
  return { title: first.label, summary, action };
}

import { rupees, type CategoryPart } from './split';

/**
 * Bills added on their own. The server reads each one, then adds a transaction
 * or attaches it to the payment it belongs to. The web and Android apps carry
 * the same file; keep them in step.
 */
export interface BillPayment {
  id: string;
  payee: string;
  date: string;
  amount: number;
  hasDocuments: boolean;
}

export interface BillDraft {
  shop: string;
  date: string;
  amount: number;
  categoryId: string | null;
  /** Set when what was bought belongs to several categories. */
  parts?: CategoryPart[];
}

export interface Bill {
  id: string;
  /** "waiting" is for the user: `problem` says why, `draft` is what was read. */
  status: 'reading' | 'waiting' | 'added' | 'matched';
  accountId: string;
  mimeType: string;
  createdAt: string;
  problem?: string;
  draft?: BillDraft;
  /** Payments a waiting bill may belong to. */
  payments?: BillPayment[];
  /** What it became, or the payment it was attached to. */
  transaction?: BillPayment;
}

/** The most pages the server reads (service.MaxReceiptPages). */
export const MAX_BILL_PAGES = 8;

/** How often to look while a bill is being read. */
export const BILL_POLL_MS = 3000;

/** Bills that were being read and no longer are, so the transaction list is out of date. */
export const settled = (before: readonly Bill[], now: readonly Bill[]): boolean =>
  before.some((bill) => bill.status === 'reading' && now.some((next) => next.id === bill.id && next.status !== 'reading'));

const named = (name: string, amount: number) => [name, amount > 0 ? rupees(amount) : ''].filter(Boolean).join(', ');

/** What a bill's row says. */
export function billText({ status, transaction, draft, problem }: Bill): { title: string; detail?: string } {
  if (status === 'reading') return { title: 'Reading a bill…', detail: 'You can carry on. It shows up here when it’s done.' };
  if (status === 'waiting') return { title: named(draft?.shop || 'A bill', draft?.amount ?? 0), detail: problem };
  const what = transaction ? named(transaction.payee || 'a transaction', transaction.amount) : 'the transaction';
  return status === 'matched'
    ? { title: `Attached to ${what}`, detail: 'You already had this payment, so nothing was added.' }
    : { title: `Added ${what}` };
}

/** The fields of a waiting bill, as text while they are edited. */
export interface BillForm {
  payeeName: string;
  accountId: string;
  date: string;
  amount: string;
  /** Blank keeps the split that was read. */
  categoryId: string;
}

export const billForm = ({ draft, accountId }: Bill): BillForm => ({
  payeeName: draft?.shop ?? '',
  accountId,
  date: draft?.date ?? '',
  amount: draft?.amount ? String(draft.amount) : '',
  categoryId: draft?.parts?.length ? '' : (draft?.categoryId ?? ''),
});

/** The split that was read, while the amount is still the one it divides. */
export const billSplit = ({ draft }: Bill, form: BillForm): CategoryPart[] | null =>
  draft?.parts?.length && Math.round(Number(form.amount) * 100) === Math.round(draft.amount * 100) ? draft.parts : null;

export interface BillFinish {
  accountId: string;
  payeeName: string;
  date: string;
  amount: number;
  categoryId: string | null;
}

/** What to send, or what's missing from the form. */
export function finishBill(bill: Bill, form: BillForm): BillFinish | string {
  const amount = Number(form.amount);
  if (!form.payeeName.trim()) return 'Enter who you paid.';
  if (!Number.isFinite(amount) || amount <= 0) return 'Enter an amount above zero.';
  if (!/^\d{4}-\d{2}-\d{2}$/.test(form.date)) return 'Choose the date you paid.';
  if (!form.accountId) return 'Choose the account you paid from.';
  if (!form.categoryId && !billSplit(bill, form)) return 'Choose a category.';
  return { accountId: form.accountId, payeeName: form.payeeName.trim(), date: form.date, amount, categoryId: form.categoryId || null };
}

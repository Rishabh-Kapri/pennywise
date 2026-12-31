/**
 * What was read off a receipt, as the document library shows it. The web and
 * Android apps carry the same file; keep them in step.
 */
export interface ReadItem {
  name: string;
  /** In plain words: "milk". */
  what?: string;
  amount: number;
  category?: string;
}

export interface ReadExtra {
  name: string;
  amount: number;
  /** A discount the item prices already have, so it isn't taken off again. */
  included?: boolean;
}

export const extraNote = (extra: ReadExtra) => (extra.included ? 'already in the prices' : '');

/** One model call of a reading, failed ones too. */
export interface ReadingCall {
  purpose: string;
  provider: string;
  model: string;
  /** It ran somewhere other than the owner's own server. */
  cloud: boolean;
  status: 'ok' | 'error' | 'cancelled';
  latencyMs: number;
  inputTokens?: number;
  outputTokens?: number;
  /** Millionths of a US dollar. Absent when nobody said. */
  costMicros?: number;
  stopReason?: string;
  /** What the provider said, for the budget's owner. */
  error?: string;
  startedAt: string;
}

/** How a receipt was read. */
export interface ReadingRun {
  requestedAt: string;
  attempts: number;
  /** It was sent past the model's privacy settings. */
  privacyIgnored?: boolean;
  calls: ReadingCall[];
}

export interface DocumentReading {
  status: 'none' | 'queued' | 'reading' | 'ready' | 'failed';
  error?: string;
  shop?: string;
  date?: string;
  items?: ReadItem[];
  /** Charges, and discounts below zero. */
  extras?: ReadExtra[];
  total?: number;
  /** What doesn't add up, in words. */
  problem?: string;
  run?: ReadingRun;
}

/** GET documents/reading */
export interface ReceiptAutomation {
  enabled: boolean;
  /** Only the budget's owner can change it. */
  canEdit: boolean;
  /** Payments with a receipt that was never read. */
  unread: number;
}

interface Readable {
  transactionId: string;
  reading?: DocumentReading;
}

/** Items shown before the rest are folded away. */
export const ITEMS_SHOWN = 6;

export const AUTOMATION_TITLE = 'Read receipts when attached';
export const AUTOMATION_INTRO =
  'Lists what you bought, so you can search for it here or ask Penny. Uses your receipts model from Settings → AI. Receipts from shops\' emails are read too, only on your own server. Payments don\'t change.';
export const OWNER_ONLY = "Only the budget's owner can change this.";

export const isPending = (reading?: DocumentReading) => reading?.status === 'queued' || reading?.status === 'reading';

/** The payments whose receipts are being read or wait for it. */
export const pendingPayments = (docs: readonly Readable[]) =>
  [...new Set(docs.filter((doc) => isPending(doc.reading)).map((doc) => doc.transactionId))];

/** Every payment shown, those being read first, for looking at their readings again. */
export const shownPayments = (docs: readonly Readable[]) =>
  [...new Set([...pendingPayments(docs), ...docs.filter((doc) => doc.reading).map((doc) => doc.transactionId)])].slice(0, 100);

/** The list with newer readings in place. Pages of one receipt share theirs. */
export function withReadings<T extends Readable & { id: string }>(docs: readonly T[], fresh: readonly T[]): T[] {
  const byId = new Map(fresh.map((doc) => [doc.id, doc.reading]));
  return docs.map((doc) => (byId.has(doc.id) ? { ...doc, reading: byId.get(doc.id) } : doc));
}

export const withPaymentReading = <T extends Readable>(docs: readonly T[], transactionId: string, reading: DocumentReading): T[] =>
  docs.map((doc) => (doc.transactionId === transactionId && doc.reading ? { ...doc, reading } : doc));

/** One line for how far a reading got. */
export function readingText(reading: DocumentReading): string {
  switch (reading.status) {
    case 'none':
      return 'Not read yet';
    case 'queued':
      return 'Waiting to be read';
    case 'reading':
      return 'Being read…';
    case 'failed':
      return reading.error ?? "The receipt couldn't be read.";
    default: {
      const count = reading.items?.length ?? 0;
      return count === 0 ? 'No items found' : `${count} ${count === 1 ? 'item' : 'items'}`;
    }
  }
}

export const readLabel = ({ status }: DocumentReading) =>
  status === 'none' ? 'Read' : status === 'failed' ? 'Try again' : 'Read again';

/** A model picked to read one receipt with. */
export interface ReadWith {
  modelId: string;
  /** Send it even though the model's privacy settings keep receipts from it. */
  ignorePrivacy?: boolean;
}

export const PICK_LABEL = 'Use another model';
export const PICK_NOTE = 'For this receipt only. Your usual model still picks the categories.';
export const NO_MODELS = 'Add a model that can see pictures in Settings → AI.';

/** One that only waits, say for a server that is off, can go to another model. */
export const canPickModel = ({ status }: DocumentReading) => status !== 'reading';

/** What the owner agrees to by sending a receipt to a model they kept receipts from. */
export const overrideNote = (model: string) =>
  `Your privacy settings keep receipts from ${model}. It will get every receipt on this payment as it is, with any name, address or phone number printed on it. Your settings stay as they are.`;

export const pickAction = (blocked: boolean) => (blocked ? 'Send it anyway' : 'Read with this model');

/** "milk · Groceries": what the printed name means and where it goes. */
export const itemNote = ({ what, category }: ReadItem) => [what, category].filter(Boolean).join(' · ');

export const DETAILS_TITLE = 'Technical details';

const STEPS: Record<string, string> = {
  receipt_read: 'Read the receipt',
  receipt_categorize: 'Chose categories',
  embedding: 'Compared with past purchases',
};

export const callTitle = ({ purpose }: ReadingCall) => STEPS[purpose] ?? purpose.replaceAll('_', ' ');

/** Where the model ran: "your server", or who ran it. */
export const callPlace = ({ cloud, provider }: ReadingCall) => (cloud ? `${provider}, cloud` : 'your server');

export function callTime(ms: number): string {
  if (ms < 1000) return `${ms} ms`;
  const seconds = Math.round(ms / 100) / 10;
  return seconds < 60 ? `${seconds} s` : `${Math.floor(seconds / 60)} min ${Math.round(seconds % 60)} s`;
}

function callCost({ costMicros, cloud, status }: ReadingCall): string {
  if (costMicros === undefined) return cloud && status === 'ok' ? 'cost not reported' : '';
  if (costMicros === 0) return cloud ? 'free' : '';
  const dollars = costMicros / 1_000_000;
  return dollars < 0.0001 ? 'under $0.0001' : `$${dollars.toFixed(dollars < 0.01 ? 4 : 2)}`;
}

/** "27.5 s · 1,764 tokens in, 57 out · $0.0042" */
export function callFacts(call: ReadingCall): string {
  const { inputTokens, outputTokens, latencyMs, stopReason } = call;
  const count = (n: number) => n.toLocaleString('en-IN');
  return [
    callTime(latencyMs),
    inputTokens === undefined ? '' : `${count(inputTokens)} tokens in, ${count(outputTokens ?? 0)} out`,
    callCost(call),
    stopReason === 'max_tokens' ? 'cut off at its token limit' : '',
  ]
    .filter(Boolean)
    .join(' · ');
}

export const callProblem = ({ status, error }: ReadingCall) =>
  status === 'ok' ? '' : status === 'cancelled' ? 'Stopped' : error ? `Failed: ${error}` : 'Failed';

/** "2 attempts · sent past your privacy settings" */
export const runNote = ({ attempts, privacyIgnored }: ReadingRun) =>
  [attempts > 1 ? `${attempts} attempts` : '', privacyIgnored ? "sent past the model's privacy settings" : ''].filter(Boolean).join(' · ');

/** GET emailed-receipts: a receipt from email whose payment isn't known yet. */
export interface EmailedReceipt {
  id: string;
  shop: string;
  date: string;
  amount: number;
  items: string[];
  /** The likeliest first. */
  payments: { id: string; payee: string; date: string; amount: number; named: boolean }[];
}

export const EMAILED_TITLE = 'Receipts from email';
export const EMAILED_INTRO = "These don't have a payment yet. One that arrives later is matched by itself.";

/** "Milk, Bread and 3 more" */
export function boughtText(items: readonly string[]): string {
  const more = items.length - 2;
  return more > 0 ? `${items.slice(0, 2).join(', ')} and ${more} more` : items.join(', ');
}

export const unreadText = (count: number) =>
  `${count} ${count === 1 ? "payment has a receipt that hasn't" : "payments have receipts that haven't"} been read.`;

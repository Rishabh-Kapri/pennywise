// Trying things out: what the server says of each step, and the words for it.
import { outcomeLabel } from '@/features/jobs/jobTree';
import type { AIModelKind } from '@/features/onboarding/types';
import { rupees } from '@/features/transactions/split';

export type TryKind = 'message' | 'receipt' | 'words';

export const KINDS: { value: TryKind; label: string }[] = [
  { value: 'message', label: 'Bank message' },
  { value: 'receipt', label: 'Receipt' },
  { value: 'words', label: 'Words' },
];

export const KIND_NOTES: Record<TryKind, string> = {
  message: 'Goes through the same steps as a real bank message, and stops where it would be saved.',
  receipt: 'Sorts each item the way a receipt on a payment is sorted, using what people filed before.',
  words: 'Turns the words into numbers and shows what it remembers with the closest meaning.',
};

/** The steps a model can be picked for, and the kinds of model that can run them. */
export const PICKS: Record<TryKind, { step: string; label: string; kinds: AIModelKind[] }[]> = {
  message: [
    { step: 'check', label: 'Is it a payment?', kinds: ['decision', 'chat'] },
    { step: 'extract', label: 'Read the details', kinds: ['chat'] },
    { step: 'verify', label: 'Check the details', kinds: ['decision'] },
    { step: 'predict', label: 'Choose a category', kinds: ['chat'] },
  ],
  receipt: [
    { step: 'read', label: 'Read the picture', kinds: ['chat'] },
    { step: 'categorize', label: 'Sort the items', kinds: ['chat'] },
  ],
  words: [{ step: 'embed', label: 'Compare meanings', kinds: ['embedding'] }],
};

export interface TryCall {
  provider: string;
  model: string;
  cloud: boolean;
  filter?: string;
  parts: { role: string; text: string }[];
  reply?: string;
  error?: string;
  latencyMs: number;
  inputTokens?: number;
  outputTokens?: number;
  costMicros?: number;
}

export interface Alike {
  layer: 'feedback' | 'notes' | 'episodes';
  text: string;
  category?: string;
  verdict?: 'accepted' | 'corrected' | 'stated';
  score: number;
  /** The score compares meanings. Otherwise only spelling. */
  byMeaning: boolean;
}

export interface TryVector {
  text: string;
  model?: string;
  size?: number;
  numbers?: number[];
}

interface Verdict {
  messageType?: string;
  isTransaction: boolean;
  type?: string;
  confidence?: number;
}
interface Entities {
  account?: string;
  merchant?: string;
  amount: number;
  date: string;
  currency?: string;
}
export interface Prediction {
  payeeName: string;
  categoryName: string;
  confidence: number;
  reasoning?: string;
  source?: 'memory' | 'predictor';
}
interface Verified {
  valid: boolean;
  confidence: number;
  channel?: string;
  vpa?: string;
}
export interface Lookup {
  found?: Prediction;
  names: {
    name: string;
    known: boolean;
    settled?: string;
    past: { payee: string; category: string; date: string; amount?: number; applies?: 'always' | 'once' | 'depends' }[];
  }[];
}
export interface Receipt {
  shop?: string;
  date?: string;
  total: number;
  items: { name: string; what?: string; amount: number; categoryId?: string; ask?: boolean }[] | null;
}
export interface Remembered {
  item: string;
  vector: TryVector;
  alike: Alike[];
}
export interface Pick {
  item: string;
  categoryId?: string;
  like?: string;
  disputed?: boolean;
}
export interface MessageEnd {
  next: string;
  outcome?: string;
  reason?: string;
  verdict?: Verdict;
  entities?: Entities;
  prediction?: Prediction;
}
export interface ReceiptEnd {
  receipt: Receipt;
  split: { parts: { categoryId?: string; amount: number }[] | null; problem?: string };
}

interface Outputs {
  check: Verdict;
  extract: Entities & { timestamp?: string };
  verify: Verified;
  lookup: Lookup;
  predict: Prediction;
  read: Receipt;
  categorize: Receipt;
  remember: Remembered[];
  again: Pick[];
  embed: TryVector;
  alike: Alike[];
  end: MessageEnd | ReceiptEnd;
}
export type StepId = keyof Outputs;

export type TryStep = {
  [S in StepId]: {
    step: S;
    state: 'running' | 'done' | 'failed';
    ms?: number;
    output?: Outputs[S];
    error?: string;
    calls?: TryCall[];
  };
}[StepId];

export const isReceiptEnd = (end: MessageEnd | ReceiptEnd): end is ReceiptEnd => 'receipt' in end;

export const STEPS: Record<StepId, { title: string; about: string }> = {
  check: { title: 'Is it a payment?', about: 'Sign-in codes, offers and bills stop here.' },
  extract: { title: 'Read the details', about: 'A model copies out who was paid, how much and when.' },
  verify: { title: 'Check the details', about: 'A second look at the same message. It also finds how it was paid, which memory needs.' },
  lookup: { title: 'Ask memory', about: "Looks up the bank's exact name for the payee. No model and no embedding is used." },
  predict: { title: 'Choose a category', about: "Only runs when memory has no settled answer. A model on your own server also sees your earlier choices for this payee." },
  read: { title: 'Read the picture', about: 'A model copies the items and prices.' },
  categorize: { title: 'Name and sort each item', about: 'A model says what each item is in plain words, and picks a first category.' },
  remember: { title: 'Look for similar things', about: 'Each plain name becomes an embedding, to find what people filed before with a close meaning.' },
  again: { title: 'Sort again, going by those', about: 'Items filed before under the same name skip this. The rest go back to the model with the similar ones.' },
  embed: { title: 'Turn the words into numbers', about: 'An embedding is a long list of numbers. Texts that mean similar things get similar numbers.' },
  alike: { title: 'Compare with what it remembers', about: '1 is the same meaning. There is no cut-off: whoever asks decides what applies.' },
  end: { title: 'What would happen', about: '' },
};

/** What a message would come to. */
export function endText({ next, outcome, reason, entities, prediction, verdict }: MessageEnd): string {
  if (next === 'transaction.create' && entities && prediction) {
    const sum = rupees(Math.abs(entities.amount));
    const way = verdict?.type === 'credit' ? 'from' : 'to';
    return `${sum} ${way} ${prediction.payeeName || entities.merchant || 'an unknown payee'} would be added in ${prediction.categoryName}, waiting for your approval.`;
  }
  const others: Record<string, string> = {
    'bill.save': 'It would be added to Upcoming bills.',
    'bill.read': "It is a bill, so its PDF would be read next. That isn't tried here.",
    'refund.save': 'It would show under Money owed to me, to say whether you expect it.',
    'receipt.email': "It is a shop's receipt, so its items would be read next. Try them under Receipt.",
    'statement.fetch': 'It is a statement, so its PDF would go to Reconcile.',
  };
  if (others[next]) return others[next];
  return [outcome === 'needs_review' ? 'It would wait for you in Review.' : `${outcomeLabel(outcome ?? '')}.`, sentence(reason)].filter(Boolean).join(' ');
}

/** Who chose the category. */
export const sourceText = ({ source }: Prediction) =>
  source === 'memory' ? 'Memory answered, so no model chose the category.' : 'Memory had no settled answer, so a model chose the category.';

/** What memory holds under one of the payee's names. */
export function nameText({ known, settled, past }: Lookup['names'][number]): string {
  if (settled) return `Settled: ${settled}`;
  if (!known) return 'Nobody has filed a payment to this name yet';
  return past.length ? "Known, but the choices don't settle it" : 'Known, but it was forgotten';
}

export const appliesText = (applies?: string) =>
  ({ once: 'just this once', always: 'from now on', depends: 'it depends' })[applies ?? ''] ?? '';

/** Where something remembered comes from. */
export function alikeText({ layer, category, verdict }: Alike): string {
  if (layer === 'episodes') return 'A purchase of yours';
  if (layer === 'notes') return 'What a word means here';
  const how = { corrected: 'moved to', accepted: 'kept in', stated: 'put in' }[verdict ?? 'stated'];
  return `${how[0].toUpperCase()}${how.slice(1)} ${category}`;
}

/** Items typed as "desk lamp 499", one on each line. The price is the last number. */
export function parseItems(text: string): { items: { name: string; amount: number }[]; problem?: string } {
  const items = [];
  for (const line of text.split('\n').map((l) => l.trim()).filter(Boolean)) {
    const match = /^(.*\S)[\s:=-]+(?:₹|rs\.?|inr)?\s*(\d[\d,]*(?:\.\d{1,2})?)$/i.exec(line);
    const amount = match ? Number(match[2].replaceAll(',', '')) : 0;
    if (!match || !amount) return { items: [], problem: `Add a price at the end of “${line}”.` };
    items.push({ name: match[1], amount });
  }
  return { items };
}

export const percent = (share: number) => `${Math.round(share * 100)}%`;
export const seconds = (ms: number) => (ms < 1000 ? `${ms} ms` : `${(ms / 1000).toFixed(1)} s`);

function sentence(text?: string): string {
  if (!text) return '';
  const start = text[0].toUpperCase() + text.slice(1);
  return /[.!?]$/.test(start) ? start : `${start}.`;
}

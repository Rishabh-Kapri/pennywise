// Trying things out: what the server says of each step, and the words for it.
import { outcomeLabel } from '@/features/jobs/jobTree';
import { inCloud, privacyRule } from '@/features/onboarding/modelPrivacy';
import type { AIModel, AIModelKind } from '@/features/onboarding/types';
import { rupees } from '@/features/transactions/split';
import { formatDate } from '@/utils/date.utils';

export type TryKind = 'message' | 'file' | 'words' | 'cases';

/** What a file is. Left out, a model says. */
export type FileKind = 'statement' | 'receipt';

export const KINDS: { value: TryKind; label: string }[] = [
  { value: 'message', label: 'Bank message' },
  { value: 'file', label: 'Statement or receipt' },
  { value: 'words', label: 'Words' },
  { value: 'cases', label: 'Test cases' },
];

export const KIND_NOTES: Record<TryKind, string> = {
  message: 'Goes through the same steps as a real bank message, and stops where it would be saved.',
  file: 'Reads a statement into rows and checks that they add up, or sorts the items of a receipt.',
  words: 'Turns the words into numbers and shows what it remembers with the closest meaning.',
  cases: 'Twenty payments of a made-up household, each with a known right answer. Run them with different models to see which one weighs what is going on best.',
};

/** What a step's models are, and the ways one can be used when there are several. */
export interface PickDef {
  step: string;
  label: string;
  kinds: AIModelKind[];
  /** Its privacy settings must allow this. */
  task?: 'statements' | 'receipts';
  ways?: { adapter: string; label: string }[];
}

/** From the PDF's own text, or from pictures of its pages, for a scan. */
const READERS = [
  { adapter: 'llm', label: 'Text' },
  { adapter: 'glm_ocr', label: 'Pictures' },
];

const STATEMENT_PICKS: PickDef[] = [
  { step: 'statement.extract', label: 'Read the statement', kinds: ['chat'], task: 'statements', ways: READERS },
  { step: 'statement.fallback', label: "Read it again if it doesn't add up", kinds: ['chat'], task: 'statements', ways: READERS },
];
const RECEIPT_PICKS: PickDef[] = [
  { step: 'read', label: 'Read the picture', kinds: ['chat'], task: 'receipts' },
  { step: 'categorize', label: 'Sort the items', kinds: ['chat'], task: 'receipts' },
];

/** The steps a model can be picked for. */
export const PICKS = {
  message: [
    { step: 'check', label: 'Is it a payment?', kinds: ['decision', 'chat'] },
    { step: 'extract', label: 'Read the details', kinds: ['chat'] },
    { step: 'verify', label: 'Check the details', kinds: ['decision'] },
    { step: 'predict', label: 'Choose a category', kinds: ['chat'] },
  ],
  identify: [{ step: 'identify', label: 'Say what it is', kinds: ['chat'], task: 'statements' }],
  statement: STATEMENT_PICKS,
  receipt: RECEIPT_PICKS,
  typed: [RECEIPT_PICKS[1]],
  decide: [{ step: 'decide', label: 'Weigh it and decide', kinds: ['chat'] }],
  words: [{ step: 'embed', label: 'Compare meanings', kinds: ['embedding'] }],
} satisfies Record<string, PickDef[]>;

/** The options of one step: a model, or a model and a way to use it. Values are "model" or "model/adapter". */
export function modelOptions({ kinds, task, ways }: PickDef, models: AIModel[], showAll: boolean) {
  const kept = (m: AIModel) => task && privacyRule(m, m.privacy, task).mode === 'off' && !(showAll && inCloud(m));
  const fits = models.filter((m) => kinds.includes(m.kind) && !kept(m));
  if (!ways) return fits.map((m) => ({ value: m.id, label: m.slug }));
  return fits.flatMap((m) => ways.map((way) => ({ value: `${m.id}/${way.adapter}`, label: `${way.label}: ${m.slug}` })));
}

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
/** Where UPI payments to people of about this amount went. */
export interface History {
  from: number;
  to: number;
  months: number;
  groups: { payee: string; category: string; payments: number; sameTime?: number }[];
}
interface Predicted extends Prediction {
  choices?: { payee: string; category: string; date: string; amount?: number }[];
  people?: History;
}
export interface StatementRow {
  date: string;
  description: string;
  payee?: string;
  amount: number;
  direction: string;
  balance?: number;
  /** Printed on the row of a card statement. Below zero when taken back. */
  rewardPoints?: number;
}
export interface Statement {
  sections: {
    accountLabel: string;
    accountNumber: string;
    kind?: string;
    periodStart?: string;
    periodEnd?: string;
    openingBalance?: number;
    closingBalance?: number;
    totalDue?: number;
    rows: StatementRow[] | null;
  }[];
  addsUp: boolean;
  reasons?: string[];
  /** The budget's own reader can't read PDFs, so a model did. */
  instead?: boolean;
}
/** A row that was read, but not as the bank has it. */
export interface Difference {
  bank: StatementRow;
  read: StatementRow;
  wrong: ('date' | 'amount' | 'direction' | 'balance' | 'points')[];
}
/** A reading beside the bank's own CSV, which is taken as right. */
export interface Comparison {
  /** In the CSV. */
  rows: number;
  right: number;
  wrong: Difference[];
  missing: StatementRow[];
  extra: StatementRow[];
  /** On how many rows the CSV has points, when none were read at all. */
  pointsUnread?: number;
  bankFrom?: string;
  bankTo?: string;
  readFrom?: string;
  readTo?: string;
}
export interface Compared {
  first: Comparison;
  again?: Comparison;
}
export interface StatementEnd {
  statement: Statement;
  kept: 'statement.extract' | 'statement.fallback';
  /** The kept reading, when there was a CSV. */
  compared?: Comparison;
}
export interface LifeEvent {
  text: string;
  start?: string;
  end?: string;
}
export interface Fact {
  text: string;
  day: string;
  amount?: number;
  category?: string;
  tags?: string[];
}
export interface Situation {
  payment: { merchant: string; amount: number; currency?: string; moneyIn?: boolean; day: string; clock?: string; channel?: string; paidBy?: string; place?: string; message?: string };
  events: LifeEvent[];
  usualCategory?: string;
  past: Fact[];
  repeats?: boolean;
  meanings?: string[];
  purchases?: Fact[];
  tags: string[] | null;
}
export interface Gathered extends Situation {
  /** Too far from the payment to matter. */
  left: LifeEvent[];
  think: boolean;
}
export interface Decision {
  ask?: string;
  categoryName?: string;
  tags: { name: string; new?: boolean }[] | null;
  event?: string;
  onlyThis: boolean;
  why: string;
  lookups: { in: 'payments' | 'purchases'; for: string; found: Fact[] }[] | null;
}
/** A message whose category was weighed. */
export interface DecidedEnd {
  decision?: Decision;
  payee: string;
  usual?: string;
  review?: string;
  verdict: Verdict;
  entities: Entities;
}
export interface CasesEnd {
  right: number;
  cases: number;
}
export interface CaseResult {
  title: string;
  situation: Situation;
  decision?: Decision;
  wrong: string[];
  right: boolean;
}
export interface FileEnd {
  file: 'other';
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

export type End = MessageEnd | ReceiptEnd | StatementEnd | FileEnd | DecidedEnd | CasesEnd;

interface Outputs {
  check: Verdict;
  extract: Entities & { timestamp?: string };
  verify: Verified;
  lookup: Lookup;
  predict: Predicted;
  gather: Gathered;
  decide: Decision;
  identify: { kind: FileKind | 'other'; why?: string };
  'statement.extract': Statement;
  'statement.fallback': Statement;
  compare: Compared;
  read: Receipt;
  categorize: Receipt;
  remember: Remembered[];
  again: Pick[];
  embed: TryVector;
  alike: Alike[];
  end: End;
}
export type StepId = keyof Outputs;

interface StepOf<S extends string, O> {
  step: S;
  state: 'running' | 'done' | 'failed';
  ms?: number;
  /** What a running step is at. */
  doing?: string;
  output?: O;
  error?: string;
  calls?: TryCall[];
}

/** One made-up case. */
export type CaseStep = StepOf<`case.${string}`, CaseResult>;
export type PlainStep = { [S in StepId]: StepOf<S, Outputs[S]> }[StepId];
export type TryStep = PlainStep | CaseStep;

export const isCase = (step: TryStep): step is CaseStep => step.step.startsWith('case.');


export const STEPS: Record<StepId, { title: string; about: string }> = {
  check: { title: 'Is it a payment?', about: 'Sign-in codes, offers and bills stop here.' },
  extract: { title: 'Read the details', about: 'A model copies out who was paid, how much and when.' },
  verify: { title: 'Check the details', about: 'A second look at the same message. It also finds how it was paid, which memory needs.' },
  lookup: { title: 'Ask memory', about: "Looks up the bank's exact name for the payee. No model and no embedding is used." },
  predict: { title: 'Choose a category', about: "Only runs when memory has no settled answer. A model on your own server also sees your earlier choices for this payee." },
  identify: { title: 'What is this file?', about: 'A model looks at the first page. If it is wrong, say so and read it again.' },
  'statement.extract': { title: 'Read the statement', about: 'Page by page, into rows. Then the rows are added up and compared with the balances the statement prints.' },
  'statement.fallback': { title: 'Read it again', about: "Runs when the rows didn't add up, or nothing was printed to check them against. The better reading is kept." },
  compare: { title: "Compare with the bank's CSV", about: 'The CSV is taken as right and no model reads it. Dates, amounts, in or out, balances and reward points are compared. Descriptions only help to pair the rows, since banks word them differently in each file.' },
  gather: { title: 'Gather what might matter', about: 'What is going on around that day, earlier payments, tags and things bought. No model is used.' },
  decide: { title: 'Weigh it and decide', about: 'A model reasons about all of that, and may look up earlier payments or purchases first.' },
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
  if (outcome === 'statement') return 'It is a statement, so its PDF would be read next. Attach the PDF to try that too.';
  return [outcome === 'needs_review' ? 'It would wait for you in Review.' : `${outcomeLabel(outcome ?? '')}.`, sentence(reason)].filter(Boolean).join(' ');
}

export const placeText = ({ categoryName, tags }: Decision) =>
  [categoryName, ...(tags ?? []).map((tag) => `#${tag.name}${tag.new ? ' (new tag)' : ''}`)].filter(Boolean).join(' · ');

/** What a weighed payment would come to. */
export function decidedText({ decision, usual, payee, entities, verdict }: DecidedEnd): string {
  const foreign = entities.currency && entities.currency !== 'INR';
  const sum = foreign ? `${entities.currency} ${Math.abs(entities.amount)}` : rupees(Math.abs(entities.amount));
  const paid = `${sum} ${verdict.type === 'credit' ? 'from' : 'to'} ${payee || 'an unknown payee'}`;
  if (decision?.ask) return `${paid}: it would ask you “${decision.ask}”`;
  return `${paid} would be added in ${decision ? placeText(decision) : usual}, waiting for your approval.`;
}

/** A day as the server writes it, "2026-12-10T00:00:00Z", without moving it into another time zone. */
export function dayText(at: string): string {
  const [year, month, day] = at.slice(0, 10).split('-').map(Number);
  return formatDate(new Date(year, month - 1, day), { day: 'numeric', month: 'short', year: 'numeric' }, 'en-IN');
}

/** "10 Dec 2026 to 22 Dec 2026", as the server read an event's days. */
export function eventDays({ start, end }: LifeEvent): string {
  if (!start && !end) return 'no dates, so it always counts';
  if (!start) return `until ${dayText(end!)}`;
  if (!end) return `from ${dayText(start)}`;
  return start === end ? dayText(start) : `${dayText(start)} to ${dayText(end)}`;
}

/** Who made an old entry of the list from before memory. */
export const olderText = ({ confidence }: Prediction) =>
  `Memory has no answer for this name yet. This one comes from the list Pennywise kept before memory, ${
    confidence >= 1 ? 'from a choice somebody made' : 'where it was added by itself after an earlier payment'
  }. The next payment you approve or refile under this name teaches memory, which then answers instead.`;

export const fileKindText = (kind: FileKind | 'other') =>
  ({ statement: 'A bank or card statement', receipt: 'A receipt or bill', other: 'Neither a statement nor a receipt' })[kind];

export const rowCount = ({ sections }: Statement) => sections.reduce((sum, section) => sum + (section.rows?.length ?? 0), 0);

/** Whether the rows can be trusted. */
export function checkText(statement: Statement): string {
  const rows = rowCount(statement);
  if (rows === 0) return 'No rows were found.';
  const found = `${rows} ${rows === 1 ? 'row' : 'rows'}`;
  return statement.addsUp ? `${found}, and they add up to the printed balances.` : `${found}, but they couldn't be confirmed.`;
}

/** "118 of 120 rows right, 1 wrong, 1 missing". */
export const scoreText = ({ rows, right, wrong, missing, extra }: Comparison) =>
  [
    `${right} of ${rows} rows right`,
    wrong.length && `${wrong.length} wrong`,
    missing.length && `${missing.length} missing`,
    extra.length && `${extra.length} not in the CSV`,
  ]
    .filter(Boolean)
    .join(', ');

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

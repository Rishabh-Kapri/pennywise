import { readableDay } from '../../utils/day';
import { rupees } from '../transactions/split';
import { MESSAGE_STEPS, type MessageStep } from './jobTree';

/**
 * The same file as the other app's: a test compares them.
 *
 * What the pipeline read from a message, and which step read it. Every step's
 * job carries what the ones before it found, so the last job has all of it.
 */

interface Verdict {
  messageType?: string;
  isTransaction?: boolean;
  type?: string;
}
interface Entities {
  account?: string;
  merchant?: string;
  amount?: number;
  date?: string;
  currency?: string;
  channel?: string;
  vpa?: string;
  ref?: string;
}
interface Prediction {
  payeeName?: string;
  categoryName?: string;
  source?: string;
}
export interface MessageRead {
  verdict?: Verdict;
  entities?: Entities;
  prediction?: Prediction;
}

/** The parts of a job's detail and of a parked message's review this reads. */
interface Detail {
  type: string;
  payload?: unknown;
  result?: unknown;
}
interface Review extends MessageRead {
  draft?: MessageRead;
  suggestion?: Prediction;
}

export interface MessageField {
  label: string;
  value?: string;
  /** The type of the step that finds it. */
  from: string;
  unsure?: boolean;
}

const CHANNELS: Record<string, string> = { UPI: 'UPI', CARD: 'Card', NEFT: 'NEFT', IMPS: 'IMPS', NACH: 'Auto-debit' };

const KINDS: Record<string, string> = {
  bill: 'Bill',
  statement: 'Statement',
  mandate: 'Autopay set up',
  payment_failed: 'Failed payment',
  receipt: 'Receipt',
  refund: 'Refund on its way',
};

/** What each step does, in a sentence. */
export const STEP_NOTES: Record<string, string> = {
  'message.received': 'Is this a payment at all? Offers and login alerts stop here.',
  'message.extract': 'The amount, the shop and the date are read out of the message.',
  'message.verify': 'Every detail is compared with the message again before it’s trusted.',
  'message.lookup': 'Your payee rules and past payments are searched for this shop.',
  'message.predict': 'The payee and category are chosen from your own.',
  'transaction.create': 'The transaction is added once. The same message can’t add it twice.',
  'transaction.learn': 'What it became is remembered for the next payment like it.',
};

const order = (type: string) => MESSAGE_STEPS.findIndex((step) => step.type === type);
export const stepType = (step: MessageStep) => MESSAGE_STEPS.find(({ label }) => label === step.label)?.type ?? '';
/** Whether `from` has run by the time the message is at `at`. */
export const reachedBy = (at: string, from: string) => order(from) <= order(at);

/** Go's zero time means no date was read. */
const realDay = (value?: string) => (value && !value.startsWith('0001') ? value.slice(0, 10) : undefined);

const text = (value: unknown) => (typeof value === 'string' && value ? value : undefined);

/** From the detail of the last step that ran, or a parked message's review. */
export function readFrom(detail?: Detail, review?: Review): MessageRead {
  const payload = (detail?.payload ?? {}) as MessageRead;
  const output = ((detail?.result as { output?: Record<string, unknown> } | null)?.output ?? {}) as Record<string, unknown>;
  const read: MessageRead = { verdict: payload.verdict, entities: payload.entities, prediction: payload.prediction };
  // Its own finding is in its result; the payload has only the earlier steps'.
  switch (detail?.type) {
    case 'message.received':
      read.verdict = 'messageType' in output || 'isTransaction' in output ? (output as Verdict) : undefined;
      break;
    case 'message.extract':
      // A refund or a bill has other names for the same things.
      if (typeof output.amount === 'number') {
        read.entities = {
          ...(output as Entities),
          merchant: text(output.merchant) ?? text(output.party) ?? text(output.biller),
          date: text(output.timestamp) ?? text(output.dueDate),
          ref: text(output.reference),
        };
      }
      break;
    case 'message.verify': {
      const { channel, vpa, ref, account } = output as Entities;
      read.entities = { ...read.entities, channel, vpa, ref, account: read.entities?.account || account };
      break;
    }
    case 'message.lookup':
      if (output.match) read.prediction = { ...(output.match as Prediction), source: 'memory' };
      break;
    case 'message.predict':
      if (output.payeeName || output.categoryName) read.prediction = output as Prediction;
      break;
  }
  return {
    verdict: read.verdict ?? review?.draft?.verdict,
    entities: review?.entities ?? read.entities ?? review?.draft?.entities,
    prediction: read.prediction ?? review?.draft?.prediction ?? review?.suggestion,
  };
}

function kindOf({ verdict }: MessageRead): string | undefined {
  if (!verdict) return undefined;
  if (verdict.isTransaction === false) return KINDS[verdict.messageType ?? ''] ?? 'Not a payment';
  if (verdict.type === 'credit') return 'Money in';
  return verdict.type || verdict.isTransaction ? 'Payment' : undefined;
}

export function formatRead(amount: number, currency?: string): string {
  const code = currency?.trim().toUpperCase();
  if (!code || ['INR', 'RS', 'RS.', '₹'].includes(code)) return rupees(Math.abs(amount));
  return `${code} ${Math.abs(amount).toLocaleString('en-IN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`;
}

/** The details in the order the steps find them. */
export function messageFields(read: MessageRead, unsure: string[] = []): MessageField[] {
  const { entities: e, prediction: p } = read;
  const day = realDay(e?.date);
  const chosenBy = p?.source === 'memory' ? 'message.lookup' : 'message.predict';
  const kind: MessageField = { label: 'Kind', value: kindOf(read), from: 'message.received' };
  const date = day && readableDay(day);
  // Not a payment: there is nothing more to read, or only who, how much and by when.
  if (read.verdict?.isTransaction === false) {
    if (!e) return [kind];
    return [
      kind,
      { label: 'Amount', value: e.amount ? formatRead(e.amount, e.currency) : undefined, from: 'message.extract' },
      { label: 'From', value: e.merchant, from: 'message.extract' },
      { label: 'Due by', value: date, from: 'message.extract' },
      ...(e.ref ? [{ label: 'Ref', value: e.ref, from: 'message.extract' }] : []),
    ];
  }
  const fields: MessageField[] = [
    kind,
    { label: 'Amount', value: e?.amount ? formatRead(e.amount, e.currency) : undefined, from: 'message.extract', unsure: unsure.includes('amount') },
    { label: 'Payee', value: e?.merchant || undefined, from: 'message.extract', unsure: unsure.includes('merchant') },
    { label: 'Date', value: date, from: 'message.extract', unsure: unsure.includes('date') },
    { label: 'Account', value: e?.account || undefined, from: 'message.extract', unsure: unsure.includes('account') },
  ];
  if (e?.channel) fields.push({ label: 'Paid by', value: CHANNELS[e.channel] ?? e.channel, from: 'message.verify' });
  if (e?.vpa) fields.push({ label: 'UPI ID', value: e.vpa, from: 'message.verify' });
  if (e?.ref) fields.push({ label: 'Ref', value: e.ref, from: 'message.verify' });
  if (p?.payeeName && p.payeeName !== e?.merchant) fields.push({ label: 'Saved as', value: p.payeeName, from: chosenBy });
  fields.push({ label: 'Category', value: p?.categoryName || undefined, from: chosenBy });
  return fields;
}

const LETTER = 'A-Za-z0-9\\u00C0-\\u024F\\u0900-\\u0DFF';
const escape = (text: string) => text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
const MONTHS = ['jan', 'feb', 'mar', 'apr', 'may', 'jun', 'jul', 'aug', 'sep', 'oct', 'nov', 'dec'];

/** How a bank may write an amount: with or without the currency, commas and paise. */
function amountPattern(amount: number, currency = 'INR'): RegExp {
  const [whole, paise] = Math.abs(amount).toFixed(2).split('.');
  const digits = [...whole].join(',?');
  const cents = paise === '00' ? '(?:\\.00?)?' : `\\.${paise[1] === '0' ? `${paise[0]}0?` : paise}`;
  return new RegExp(`(?:(?:INR|Rs\\.?|₹|${escape(currency.trim() || 'INR')})\\s*|(?<![\\d.,]))${digits}${cents}(?![\\d]|[.,]\\d)`, 'i');
}

function datePattern(day: string): RegExp {
  const [year, month, date] = day.split('-');
  const [d, m] = [`0?${Number(date)}`, `0?${Number(month)}`];
  const y = `(?:${year}|${year.slice(2)})`;
  const name = `${MONTHS[Number(month) - 1]}[a-z]*`;
  return new RegExp(
    `(?<!\\d)(?:${year}-${month}-${date}|${d}[-/.]${m}[-/.]${y}|${d}(?:st|nd|rd|th)?[-/ ]*${name}(?:[-/,' ]*${y})?|${name}\\.? ${d}(?:,? ${y})?)(?!\\d)`,
    'i',
  );
}

export interface TextPiece {
  text: string;
  /** The step that found it; plain text has none. */
  from?: string;
}

/** The message in pieces, with the first place each detail is written marked. */
export function markText(text: string, { entities: e }: MessageRead): TextPiece[] {
  const day = realDay(e?.date);
  const digits = e?.account?.match(/\d{3,}(?!.*\d)/)?.[0].slice(-4);
  const words = (value: string) => new RegExp(`(?<![${LETTER}])${value.trim().split(/\s+/).map(escape).join('\\s+')}(?![${LETTER}])`, 'i');
  const finds: { pattern: RegExp; from: string }[] = [
    ...(e?.amount ? [{ pattern: amountPattern(e.amount, e.currency), from: 'message.extract' }] : []),
    ...(e?.vpa ? [{ pattern: words(e.vpa), from: 'message.verify' }] : []),
    ...(e?.ref ? [{ pattern: words(e.ref), from: 'message.verify' }] : []),
    ...(e?.merchant ? [{ pattern: words(e.merchant), from: 'message.extract' }] : []),
    ...(day ? [{ pattern: datePattern(day), from: 'message.extract' }] : []),
    ...(digits ? [{ pattern: new RegExp(`(?<![${LETTER}])[x*•.]*${digits}(?!\\d)`, 'i'), from: 'message.extract' }] : []),
  ];
  const marks: { start: number; end: number; from: string }[] = [];
  for (const { pattern, from } of finds) {
    const match = pattern.exec(text);
    if (!match?.[0]) continue;
    const [start, end] = [match.index, match.index + match[0].length];
    if (!marks.some((mark) => start < mark.end && mark.start < end)) marks.push({ start, end, from });
  }
  marks.sort((a, b) => a.start - b.start);
  const pieces: TextPiece[] = [];
  let at = 0;
  for (const { start, end, from } of marks) {
    if (start > at) pieces.push({ text: text.slice(at, start) });
    pieces.push({ text: text.slice(start, end), from });
    at = end;
  }
  if (at < text.length) pieces.push({ text: text.slice(at) });
  return pieces;
}

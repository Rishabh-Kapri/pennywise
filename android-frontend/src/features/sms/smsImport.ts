import { config } from '../../config/env';
import { headlessApi } from '../../utils/headlessApi';
import { installationId, SMS_INGEST_PATH, toPayload, type SmsMessage, type SmsPayload } from './smsForwarder';

/**
 * Importing past messages: the user ticks some of the inbox and only those are
 * sent. They skip the outbox, which holds 50 messages and belongs to live sync:
 * what couldn't be sent stays ticked on the screen instead. Importing doesn't
 * need live sync, since ticking a message says where it goes.
 */

/** `id` is stable across loads, so ticks survive a longer period. */
export type InboxSms = { id: string; payload: SmsPayload };

/** Messages that may be sent, newest first. Those from phone numbers aren't offered. */
export function importable(messages: SmsMessage[]): InboxSms[] {
  const found = new Map<string, InboxSms>();
  for (const message of messages) {
    const payload = message.body?.trim() ? toPayload(message, 'inbox') : null;
    if (!payload) continue;
    const id = `${payload.receivedAt}|${payload.sender}|${payload.body}`;
    found.set(id, { id, payload });
  }
  return [...found.values()].sort((a, b) => b.payload.receivedAt.localeCompare(a.payload.receivedAt));
}

const AMOUNT = /(?:₹|\brs\.?|\binr)\s*\.?\s*\d/i;
const MONEY_MOVED =
  /\b(?:debit(?:ed)?|credit(?:ed)?|spent|paid|payment|received|sent|transfer(?:red)?|withdrawn|withdrawal|deposited|charged|refund(?:ed)?|reversed|reversal|purchase|txn|transaction|due|bill|emi|autopay|mandate)\b/i;
/** A code to type in, not an alert that ends with "never share your OTP". */
const CODE = /\b\d{4,8}\s+is\b.{0,40}\b(?:otp|password|passcode|code|pin)\b|\b(?:otp|password|passcode|code)\b.{0,30}?\b(?:is|:)\s*\d{4,8}\b/i;

/**
 * Whether a message looks like a payment or a bill. Only narrows the list the
 * user picks from; the server decides what a message is.
 */
export function looksLikePayment(body: string): boolean {
  const text = body.replace(/\s+/g, ' ');
  return AMOUNT.test(text) && MONEY_MOVED.test(text) && !CODE.test(text);
}

export type ImportOutcome = {
  /** Ids the server took, whether new or already there. */
  sent: string[];
  /** How many of `sent` it already had, caught live or imported before. */
  duplicates: number;
  /** Why it stopped before the end, if it did. */
  error?: string;
};

/** Sends messages oldest first, one at a time, and stops at the first failure. */
export async function sendPicked(
  picked: InboxSms[],
  to: { userId: string; budgetId: string },
  onSent?: (count: number) => void
): Promise<ImportOutcome> {
  const outcome: ImportOutcome = { sent: [], duplicates: 0 };
  try {
    const deviceId = await installationId();
    for (const { id, payload } of [...picked].sort((a, b) => a.payload.receivedAt.localeCompare(b.payload.receivedAt))) {
      const reply = await headlessApi.post<{ jobs?: { duplicate?: boolean }[] }>(
        SMS_INGEST_PATH,
        { ...payload, deviceId },
        { baseUrl: config.ingestBaseUrl, budgetId: to.budgetId, expectedUserId: to.userId, deadline: Date.now() + 25_000 }
      );
      outcome.sent.push(id);
      if (reply.jobs?.some((job) => job.duplicate)) outcome.duplicates += 1;
      onSent?.(outcome.sent.length);
    }
  } catch (error) {
    const message = error instanceof Error ? error.message : String(error);
    outcome.error = /^403:/.test(message) ? 'You need to be an owner or editor of this budget to import messages.' : message;
  }
  return outcome;
}

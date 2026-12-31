// What a step sent to a model, in words. The same file as the other app's: a test compares them.

/** The bank message a job is about, without its markup. */
export interface JobMessage {
  source: string;
  sender?: string;
  subject?: string;
  text: string;
}

/** One request to a model, as it left after the privacy filter. */
export interface SentRequest {
  provider: string;
  model: string;
  cloud: boolean;
  status: string;
  filter: string;
  parts: { role: string; text: string }[];
  sentAt: string;
}

const FILTERS: Record<string, string> = {
  redacted: 'Only words and numbers known to be safe were sent. Blanks stand for the rest.',
  no_amounts: 'Amounts were hidden, and account numbers and other identifiers replaced.',
  aggregates: 'Amounts were hidden, and account numbers and other identifiers replaced.',
  exact: 'Account numbers and other identifiers were replaced. The rest was sent as it is.',
};

export const filterText = ({ filter }: SentRequest) => FILTERS[filter] ?? 'Sent through the privacy filter.';

/** Why there is nothing to show beside the original. */
export function nothingSentText(jobType: string, modelCalls: number): string {
  if (modelCalls === 0) return 'This step sent nothing to a model.';
  if (jobType === 'bill.read') return "What a bill's pages say isn't kept here.";
  return "What this step sent wasn't kept. Run the message again to see it.";
}

const HIDDEN = /\[(?:name|number|account|card|phone|PAN) \w+(?: ending \d{4})?\]|\[amount hidden\]|\b(?:person|upi)\d+@[\w.-]+/g;

/** The text in pieces, to mark the parts the filter hid. */
export function splitHidden(text: string): { text: string; hidden: boolean }[] {
  const pieces: { text: string; hidden: boolean }[] = [];
  let end = 0;
  for (const match of text.matchAll(HIDDEN)) {
    if (match.index > end) pieces.push({ text: text.slice(end, match.index), hidden: false });
    pieces.push({ text: match[0], hidden: true });
    end = match.index + match[0].length;
  }
  if (end < text.length) pieces.push({ text: text.slice(end), hidden: false });
  return pieces;
}

const TITLES: Record<string, string> = { instructions: 'instructions', questions: 'questions and choices' };

/** The message first; the rest opens on request. */
export function requestParts({ parts }: SentRequest) {
  return {
    message: parts.filter((part) => part.role === 'message').map((part) => part.text).join('\n\n'),
    others: parts.filter((part) => part.role !== 'message' && part.text).map((part) => ({ title: TITLES[part.role] ?? part.role, text: part.text })),
  };
}

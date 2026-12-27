// What Pennywise learned, in words. The same file as the other app's: a test compares them.

export interface LearnedPlace {
  categoryId: string;
  name: string;
  /** How many choices say so. */
  answers: number;
}

export interface Learned {
  id: string;
  kind: 'merchant' | 'category' | 'meaning' | 'preference';
  name: string;
  /** How the bank names the payee. */
  merchant?: string;
  state: 'settled' | 'open' | 'depends';
  places: LearnedPlace[];
  /** Only the person it came from sees it. */
  private: boolean;
  updatedAt: string;
}

/** Asked when a payment goes somewhere other than where its payee usually does. */
export interface PaymentQuestion {
  payee: string;
  usual: string;
  chosen: string;
}

export type Applies = 'once' | 'always' | 'depends';

export const APPLIES: { value: Applies; label: string }[] = [
  { value: 'once', label: 'Just this once' },
  { value: 'always', label: 'From now on' },
  { value: 'depends', label: 'It depends' },
];

export const questionPath = (transactionId: string) => `memory/payments/${transactionId}`;

export const questionText = ({ payee, usual, chosen }: PaymentQuestion) =>
  `${payee} usually goes in ${usual}. You put this one in ${chosen}.`;

export const answeredText = ({ payee, usual, chosen }: PaymentQuestion, applies: Applies) =>
  ({
    once: `${payee} still goes in ${usual}.`,
    always: `${payee} goes in ${chosen} from now on.`,
    depends: `Pennywise will look at each ${payee} payment on its own.`,
  })[applies];

/** Where it goes, or why that isn't settled. */
export function placeText({ kind, state, places }: Learned): string {
  if (state === 'depends') return 'Depends on the payment';
  const names = places.map((p) => p.name);
  if (state === 'settled') return names[0] ?? '';
  const either = names.length > 1 ? `${names.slice(0, -1).join(', ')} or ${names.at(-1)}` : names[0];
  if (!either) return 'Not settled';
  return names.length > 1 ? `Not settled: ${either}` : kind === 'merchant' ? `${either}, or it depends` : either;
}

/** The quieter line: the bank's name for it, what it rests on, and who sees it. */
export function basisText({ name, merchant, places, private: own }: Learned): string {
  const answers = places.reduce((sum, p) => sum + p.answers, 0);
  return [
    merchant && merchant.toLowerCase() !== name.toLowerCase() ? `${merchant} at the bank` : '',
    answers ? `from ${answers} ${answers === 1 ? 'choice' : 'choices'}` : '',
    own ? 'only you see this' : '',
  ]
    .filter(Boolean)
    .join(' · ');
}

const SECTIONS: { title: string; kinds: Learned['kind'][] }[] = [
  { title: 'Who you pay', kinds: ['merchant'] },
  { title: 'What you buy', kinds: ['category'] },
  { title: 'Your words and preferences', kinds: ['meaning', 'preference'] },
];

/** The page's sections, without empty ones. Unsettled first, then by name. */
export function learnedSections(all: Learned[], search = ''): { title: string; items: Learned[] }[] {
  const query = search.trim().toLowerCase();
  const found = all.filter((l) =>
    [l.name, l.merchant ?? '', ...l.places.map((p) => p.name)].some((text) => text.toLowerCase().includes(query)),
  );
  return SECTIONS.map(({ title, kinds }) => ({
    title,
    items: found
      .filter((l) => kinds.includes(l.kind))
      .sort((a, b) => Number(b.state === 'open') - Number(a.state === 'open') || (a.name.toLowerCase() < b.name.toLowerCase() ? -1 : 1)),
  })).filter((section) => section.items.length > 0);
}

/**
 * The arithmetic behind splitting one payment over several categories. The web
 * and Android apps carry the same file; keep them in step.
 *
 * Amounts are worked in paise and read without their sign, since every part has
 * the payment's own direction. `signedParts` puts the sign back for the API.
 */
export interface CategoryPart {
  categoryId: string;
  amount: number;
}

type Parts = readonly CategoryPart[] | null | undefined;

const paise = (amount: number) => Math.round(Math.abs(amount) * 100);
const add = (parts: readonly CategoryPart[]) => parts.reduce((sum, part) => sum + paise(part.amount), 0);

export const isSplit = (parts: Parts): parts is CategoryPart[] => (parts?.length ?? 0) > 1;

/** What the parts still leave of the payment; below zero when they come to more. */
export const unassigned = (total: number, parts: readonly CategoryPart[]) => (paise(total) - add(parts)) / 100;

/** Gives whatever `parts` leave of the payment to the row at `index`, never less than nothing. */
export function giveRest(total: number, parts: readonly CategoryPart[], index: number): CategoryPart[] {
  const others = add(parts.filter((_, i) => i !== index));
  return parts.map((part, i) => (i === index ? { ...part, amount: Math.max(0, paise(total) - others) / 100 } : part));
}

/** The row that takes up the difference when another changes: the last one, or the one before it. */
export const restRow = (parts: readonly CategoryPart[], changed: number) =>
  changed === parts.length - 1 ? parts.length - 2 : parts.length - 1;

/** Starts a split: everything stays in the category it had until an amount is typed. */
export const startSplit = (total: number, categoryId: string): CategoryPart[] => [
  { categoryId, amount: paise(total) / 100 },
  { categoryId: '', amount: 0 },
];

export function setPartAmount(total: number, parts: readonly CategoryPart[], index: number, amount: number): CategoryPart[] {
  const next = parts.map((part, i) => (i === index ? { ...part, amount: paise(amount) / 100 } : part));
  return giveRest(total, next, restRow(next, index));
}

/** Without this part, whose amount goes to the last one left. A single row is no longer a split. */
export function removePart(total: number, parts: readonly CategoryPart[], index: number): CategoryPart[] {
  const next = parts.filter((_, i) => i !== index);
  return giveRest(total, next, next.length - 1);
}

/** The category that holds the most, which the payment is filed under. */
export function mainCategory(parts: readonly CategoryPart[]): string {
  let main = parts[0];
  for (const part of parts) if (paise(part.amount) > paise(main.amount)) main = part;
  return main?.categoryId ?? '';
}

export const rupees = (amount: number) =>
  `${amount < 0 ? '-' : ''}₹${Math.abs(amount).toLocaleString('en-IN', { minimumFractionDigits: amount % 1 ? 2 : 0, maximumFractionDigits: 2 })}`;

/** What keeps a split from being saved, in words, or null when it's ready. */
export function splitProblem(total: number, parts: Parts): string | null {
  if (!isSplit(parts)) return null;
  const left = unassigned(total, parts);
  if (left > 0) return `${rupees(left)} still needs a category`;
  if (left < 0) return `The parts come to ${rupees(-left)} more than the payment`;
  if (parts.some((part) => !part.categoryId)) return 'Choose a category for each part';
  if (new Set(parts.map((part) => part.categoryId)).size < parts.length) return 'Use each category only once';
  if (parts.some((part) => paise(part.amount) === 0)) return 'Give each part an amount';
  return null;
}

/** The parts as the API takes them, in the payment's direction. */
export const signedParts = (total: number, parts: readonly CategoryPart[]): CategoryPart[] =>
  parts.map(({ categoryId, amount }) => ({ categoryId, amount: ((total < 0 ? -1 : 1) * paise(amount)) / 100 }));

/** "Tools + 1 more" for a split payment, whose category is its largest part. */
export const categoryLabel = (name: string | null | undefined, parts: Parts) =>
  name && isSplit(parts) ? `${name} + ${parts.length - 1} more` : (name ?? '');

/** How much of a split payment is in these categories; null when that's all of it or it isn't split. */
export function shareIn(parts: Parts, categoryIds: readonly string[]): number | null {
  if (!isSplit(parts) || !categoryIds.length) return null;
  const inside = parts.filter((part) => categoryIds.includes(part.categoryId));
  return inside.length && inside.length < parts.length ? add(inside) / 100 : null;
}

/** "Tools ₹4,200, Groceries ₹1,800" */
export const describeParts = (parts: readonly CategoryPart[], nameOf: (id: string) => string | undefined) =>
  parts.map((part) => `${nameOf(part.categoryId) ?? 'Category'} ${rupees(paise(part.amount) / 100)}`).join(', ');

interface Filed {
  amount: number;
  categoryId?: string | null;
  categoryParts?: CategoryPart[] | null;
}

/**
 * Where money that came back for a purchase belongs: the same split for all of
 * it (banks round, so within a rupee), one category, or 'ask' when a split
 * purchase doesn't say which part it was. Null when there is nothing to move.
 */
export function refundInto(purchase: Filed, credit: Filed): { categoryId: string } | 'split' | 'ask' | null {
  if (!purchase.categoryId) return null;
  const into = (categoryId: string) =>
    categoryId === credit.categoryId && !isSplit(credit.categoryParts) ? null : { categoryId };
  if (!isSplit(purchase.categoryParts)) return into(purchase.categoryId);
  if (Math.abs(paise(purchase.amount) - paise(credit.amount)) < 100) return isSplit(credit.categoryParts) ? null : 'split';
  const same = purchase.categoryParts.filter((part) => paise(part.amount) === paise(credit.amount));
  return same.length === 1 ? into(same[0].categoryId) : 'ask';
}

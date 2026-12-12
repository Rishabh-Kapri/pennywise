const PLAIN = /^[A-Za-z0-9 .-]*$/;

/**
 * `a.localeCompare(b, undefined, { sensitivity: 'base' })`, without the
 * collator for names made of plain characters, whose order it shares: the
 * first one a page builds holds up its first screen.
 */
export function compareNames(a: string, b: string): number {
  if (!PLAIN.test(a) || !PLAIN.test(b)) return a.localeCompare(b, undefined, { sensitivity: 'base' });
  const left = a.toLowerCase();
  const right = b.toLowerCase();
  return left === right ? 0 : left < right ? -1 : 1;
}

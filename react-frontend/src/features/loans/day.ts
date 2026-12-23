/** 5 Dec 2026 */
export const day = (value: string) =>
  new Date(value + 'T00:00:00').toLocaleDateString('en-IN', { day: 'numeric', month: 'short', year: 'numeric' });

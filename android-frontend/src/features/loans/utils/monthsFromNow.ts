/** "Mar 2031", this many months on; nothing when the loan is never paid off. */
export function monthsFromNow(months: number) {
  if (!Number.isFinite(months)) return null;
  // day 1, or adding months to the 31st spills into the month after
  const date = new Date();
  date.setDate(1);
  date.setMonth(date.getMonth() + months);
  return date.toLocaleDateString('en-IN', { month: 'short', year: 'numeric' });
}

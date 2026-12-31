const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

/** "23 Dec", with the year when it isn't this one. The same file as the other app's: a test compares them. */
export function readableDay(day: string, thisYear = new Date().getFullYear()): string {
  const [year, month, date] = day.slice(0, 10).split('-').map(Number);
  const name = MONTHS[month - 1];
  if (!name || !date) return day;
  return `${date} ${name}${year === thisYear ? '' : ` ${year}`}`;
}

/**
 * Available is the balance AFTER activity, including carryover and moves.
 * Add net spending back to recover the funds it drew on. A negative balance
 * can also be carried in, even if nothing was spent this month.
 */
export function spendingProgress(spent: number, available: number) {
  const funds = Math.max(0, Math.round((spent + available) * 100) / 100);
  const over = available < 0;
  const fraction = funds > 0 ? spent / funds : over ? 1 : 0;
  return { funds, over, fraction, percent: Math.min(100, fraction * 100) };
}

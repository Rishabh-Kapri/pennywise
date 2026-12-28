import type { LoanHistory, LoanMetadata } from '../types/loan.types';

const MAX_MONTHS = 60 * 12; // a payment smaller than the interest never ends the loan

const cents = (value: number) => Math.round(value * 100) / 100;

/** The balance and the interest paid so far after each month until the loan ends, with `extra` paid in `extraMonth`. */
export function payoffSchedule(balance: number, annualRate: number, payment: number, extra = 0, extraMonth = 1) {
  const schedule = [];
  let interestPaid = 0;
  for (let month = 1; month <= MAX_MONTHS && balance > 0; month++) {
    const interest = balance * (annualRate / 100 / 12);
    balance = Math.max(0, balance - (payment - interest + (month === extraMonth ? extra : 0)));
    interestPaid += interest;
    schedule.push({ month, balance: cents(balance), interestPaid: cents(interestPaid) });
  }
  return { months: schedule, interest: schedule.at(-1)?.interestPaid ?? 0 };
}

/**
 * How far along a loan is. The balance comes from the API's amortized history,
 * where each recorded payment first clears accrued interest; only the rest
 * reduces principal. Until it loads (or if it fails), fall back to treating
 * every payment as principal, which overstates progress.
 */
export function payoffSummary(loan: LoanMetadata, accountBalance: number, history: LoanHistory | null) {
  const paid = Math.abs(accountBalance);
  const currentBalance = history?.balance ?? Math.max(loan.originalBalance - paid, 0);
  const principalPaid = history?.principalPaid ?? paid;
  const { months, interest } = payoffSchedule(currentBalance, loan.interestRate, loan.monthlyPayment);
  const payoffDate = new Date();
  payoffDate.setMonth(payoffDate.getMonth() + months.length);
  return {
    currentBalance,
    principalPaid,
    interestPaid: history?.interestPaid ?? 0,
    remainingInterest: interest,
    payoffMonths: months.length,
    percentPaid: loan.originalBalance > 0 ? Math.min(Math.round((principalPaid / loan.originalBalance) * 100), 100) : 0,
    nextInterest: months[0]?.interestPaid ?? 0,
    payoffDate,
    exact: history !== null,
  };
}

const count = (value: number, unit: string) => `${value} ${unit}${value === 1 ? '' : 's'}`;

/** Months as "2 years 3 months". */
export function formatPayoffDuration(months: number): string {
  const years = Math.floor(months / 12);
  const rest = months % 12;
  if (years === 0) return count(rest, 'month');
  return rest === 0 ? count(years, 'year') : `${count(years, 'year')} ${count(rest, 'month')}`;
}

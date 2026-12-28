import { useMemo } from 'react';
import type { Account } from '../accounts/types';
import type { LoanHistory, LoanMetadata } from './types';
import { projectPayoff } from './utils/payoffCalculator';

/** How far along the loan is, and how it ends at the current payment. */
export function useLoanProgress(account: Account | null, loan: LoanMetadata | null, history: LoanHistory | null) {
  // Until the amortized history loads (or if it fails), every payment counts
  // as principal, which overstates progress.
  return useMemo(() => {
    if (!loan || !account) return null;
    const payments = Math.abs(account.balance ?? 0);
    const currentBalance = history ? history.balance : Math.max(loan.originalBalance - payments, 0);
    const principalPaid = history ? history.principalPaid : payments;
    const interestPaid = history ? history.interestPaid : 0;
    const projection = projectPayoff({
      currentBalance,
      interestRate: loan.interestRate,
      monthlyPayment: loan.monthlyPayment
    });
    return {
      currentBalance,
      principalPaid,
      interestPaid,
      projection,
      percentPaid:
        loan.originalBalance > 0 ? Math.min(Math.round((principalPaid / loan.originalBalance) * 100), 100) : 0,
      exact: history !== null
    };
  }, [account, loan, history]);
}

export type LoanProgress = NonNullable<ReturnType<typeof useLoanProgress>>;

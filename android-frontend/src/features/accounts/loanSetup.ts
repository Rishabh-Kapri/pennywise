import type { Account, AccountType } from './types';
import { apiClient } from '../../utils/api';
import { todayKey } from '../../utils/date';
import { isLoanNumber } from '../loans/loanRules';

/** What a new loan account is asked for, as typed. */
export interface LoanSetup {
  number: string;
  balance: string;
  start: string;
  firstEmi: string;
  rate: string;
  payment: string;
}

export const EMPTY_LOAN: LoanSetup = { number: '', balance: '', start: '', firstEmi: '', rate: '', payment: '' };

const isAmount = (text: string) => /^\d+(\.\d{0,2})?$/.test(text.trim());

export function isLoanSetupValid(loan: LoanSetup): boolean {
  return (
    isAmount(loan.balance) &&
    Number(loan.balance) > 0 &&
    isAmount(loan.rate) &&
    isAmount(loan.payment) &&
    Number(loan.payment) > 0 &&
    loan.start !== '' &&
    loan.start <= todayKey() &&
    loan.firstEmi >= loan.start &&
    isLoanNumber(loan.number)
  );
}

export async function createLoan(
  fields: { name: string; bank: string; suffix: string; type: AccountType },
  loan: LoanSetup,
  requestId: string
) {
  const { account } = await apiClient.post<{ account: Account }>('accounts/loan', {
    ...fields,
    requestId,
    metadata: {
      interestRate: Number(loan.rate),
      originalBalance: Number(loan.balance),
      monthlyPayment: Number(loan.payment),
      loanStartDate: loan.start,
      firstPaymentDate: loan.firstEmi,
      accountNumber: loan.number.trim()
    }
  });
  return account;
}

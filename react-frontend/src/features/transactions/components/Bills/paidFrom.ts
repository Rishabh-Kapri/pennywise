import type { Account } from '@/features/accounts/types/account.types';

/** The accounts a bill can be paid from: ones whose money is budgeted. */
export const paidFrom = (accounts: Account[]) =>
  accounts.filter((a) => a.id && !a.deleted && !a.closed && ['savings', 'checking', 'creditCard'].includes(a.type));

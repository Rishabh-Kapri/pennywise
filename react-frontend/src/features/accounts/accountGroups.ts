import {
  BudgetAccountNames,
  LoanAccountNames,
  TrackingAccountNames,
  type Account,
} from './types/account.types';

const accountTypeNames = [...BudgetAccountNames, ...TrackingAccountNames, ...LoanAccountNames];
const budgetAccountTypes = new Set<string>(BudgetAccountNames.map((type) => type.value));

export interface AccountGroup {
  type: string;
  name: string;
  accounts: Account[];
}

/** An asset counts at its latest value, everything else at its balance. */
export const worth = (account: Account) => account.value ?? account.balance ?? 0;

export function typeName(type: Account['type']) {
  return accountTypeNames.find((item) => item.value === type)?.name ?? type;
}

/** Budget accounts first, then one group per other type, then the hidden ones. Empty groups are left out. */
export function groupAccounts(accounts: Account[]): AccountGroup[] {
  const open = accounts.filter((account) => !account.closed);
  const otherTypes = new Set<Account['type']>([
    ...accountTypeNames.map((type) => type.value),
    ...accounts.map((account) => account.type),
  ]);
  return [
    { type: 'budget', name: 'Budget', accounts: open.filter((account) => budgetAccountTypes.has(account.type)) },
    ...[...otherTypes]
      .filter((type) => !budgetAccountTypes.has(type))
      .map((type) => ({ type, name: typeName(type), accounts: open.filter((account) => account.type === type) })),
    { type: 'hidden', name: 'Hidden accounts', accounts: accounts.filter((account) => account.closed) },
  ].filter((group) => group.accounts.length > 0);
}

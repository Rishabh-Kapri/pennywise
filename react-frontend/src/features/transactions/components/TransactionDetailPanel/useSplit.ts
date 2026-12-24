import { useAppSelector } from '@/app/hooks';
import { BudgetAccountNames } from '@/features/accounts/types/account.types';
import { isSplit, mainCategory, type CategoryPart } from '../../split';
import type { Transaction } from '../../types/transaction.types';
import { transactionNet } from '../../utils/amount';

const budgetAccounts = new Set<string>(BudgetAccountNames.map(({ value }) => value));

export interface SplitHandlers {
  onChange: (key: 'categoryParts', parts: CategoryPart[]) => void;
  onCategory: (id: string, name: string) => void;
}

/** Whether a transaction can be split, and putting parts on it. */
export function useSplit(txn: Transaction, { onChange, onCategory }: SplitHandlers) {
  const categories = useAppSelector((state) => state.categories.allCategories);
  const account = useAppSelector((state) => state.accounts.allAccounts.find((a) => a.id === txn.accountId));
  const payee = useAppSelector((state) => state.payees.allPayees.find((p) => p.id === txn.payeeId));
  const total = transactionNet(txn);
  const nameOf = (id: string) => categories.find((c) => c.id === id)?.name;

  // The payment is filed under its largest part; with one row left that row is its category.
  const change = (parts: CategoryPart[]) => {
    const id = mainCategory(parts.length ? parts : (txn.categoryParts ?? []).filter((part) => part.categoryId));
    onChange('categoryParts', isSplit(parts) ? parts : []);
    onCategory(id, nameOf(id) ?? '');
  };

  const canSplit =
    total !== 0 && !txn.transferAccountId && !payee?.transferAccountId && (!account || budgetAccounts.has(account.type));
  return { total, canSplit, change, nameOf };
}

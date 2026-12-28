import { useAppSelector } from '../../../app/hooks';
import { BudgetAccountNames } from '../../accounts/types';
import { isSplit, mainCategory, startSplit, type CategoryPart } from '../split';
import type { DraftOptions } from './useDraftOptions';
import type { TransactionForm } from './useTransactionDraft';

const budgetAccounts = new Set<string>(BudgetAccountNames.map(({ value }) => value));

/** Splitting the draft over categories: whether it can be, what the split starts from, and taking a new one. */
export function useDraftSplit({ draft, total, update }: TransactionForm, options: DraftOptions) {
  const account = useAppSelector((state) => state.accounts.allAccounts.find((item) => item.id === draft.accountId));
  const inflowId = useAppSelector((state) => state.budgets.selectedBudget?.metadata?.inflowCategoryId);
  const active = isSplit(draft.categoryParts);
  const current = draft.categoryParts ?? [];

  return {
    active,
    canSplit: active || (total > 0 && !options.isTransfer && (!account || budgetAccounts.has(account.type))),
    parts: active ? current : startSplit(total, draft.categoryId === inflowId ? '' : (draft.categoryId ?? '')),
    categoryOptions: options.categoryOptions.filter((option) => option.group !== 'Inflow'),
    nameOf: (id: string) => options.categoryOptions.find((option) => option.id === id)?.label,
    /** Fewer than two parts is no split. With none left, the payment stays in its largest part's category. */
    apply: (parts: CategoryPart[]) =>
      update({
        categoryParts: isSplit(parts) ? parts : [],
        categoryId: mainCategory(parts.length ? parts : current) || null
      })
  };
}

export type DraftSplit = ReturnType<typeof useDraftSplit>;

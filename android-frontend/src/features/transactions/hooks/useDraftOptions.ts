import { useAppSelector } from '../../../app/hooks';
import { usePickerOptions } from '../usePickerOptions';
import type { TxnDraft } from '../transactionDraft';

/** The picker lists for a draft, and the names of what it has picked. */
export function useDraftOptions(draft: TxnDraft) {
  const selectedMonth = useAppSelector((state) => state.budgets.selectedMonth);
  const accounts = useAppSelector((state) => state.accounts.allAccounts);
  const payees = useAppSelector((state) => state.payees.allPayees);
  const { accountOptions, payeeOptions, allPayeeOptions, categoryOptions } = usePickerOptions(draft.date.slice(0, 7) || selectedMonth);

  const accountName = accountOptions.find((option) => option.id === draft.accountId)?.label
    ?? accounts.find((account) => account.id === draft.accountId)?.name;
  const payeeName = allPayeeOptions.find((option) => option.id === draft.payeeId)?.label;
  const categoryName = categoryOptions.find((option) => option.id === draft.categoryId)?.label;
  const isTransfer = Boolean(payees.find((payee) => payee.id === draft.payeeId)?.transferAccountId);

  return { accountOptions, payeeOptions, categoryOptions, accountName, payeeName, categoryName, isTransfer };
}

export type DraftOptions = ReturnType<typeof useDraftOptions>;

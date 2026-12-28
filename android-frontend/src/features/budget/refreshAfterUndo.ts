import type { AppDispatch } from '../../app/store';
import { fetchAllAccounts } from '../accounts/store/accountSlice';
import { fetchAllCategoryGroups, fetchInflowAmount } from '../category/store/categorySlice';
import { fetchAllTransactions } from '../transactions/store/transactionSlice';

/** Undo can restore transactions as well as assignments, so account balances and lists change too. */
export function refreshAfterUndo(dispatch: AppDispatch, month: string) {
  if (month) dispatch(fetchAllCategoryGroups(month));
  dispatch(fetchInflowAmount());
  dispatch(fetchAllAccounts());
  dispatch(fetchAllTransactions());
}

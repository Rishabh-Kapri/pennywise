import { useAppDispatch } from '@/app/hooks';
import { fetchAllAccounts } from '@/features/accounts/store/accountSlice';
import { fetchAllPayees } from '@/features/payees/store/payeeSlice';
import { fetchPendingApprovalCount } from '../../store/transactionSlice';
import { AddBill } from './AddBill';
import { BillList } from './BillList';
import { useBills } from './useBills';
import styles from './BillList.module.css';

interface Props {
  accountId: string;
  budgetId: string;
  /** Whether the upload dialog is open. */
  adding: boolean;
  onCloseAdding: () => void;
  onListChanged: () => void;
}

/** The user's added bills above the transactions, and the dialog that uploads one. */
export function Bills({ accountId, budgetId, adding, onCloseAdding, onListChanged }: Props) {
  const dispatch = useAppDispatch();
  const bills = useBills(budgetId, () => {
    onListChanged();
    dispatch(fetchPendingApprovalCount(accountId));
    dispatch(fetchAllAccounts());
    dispatch(fetchAllPayees());
  });

  return (
    <>
      <div className={styles.bills}>
        <BillList bills={bills} />
      </div>
      {adding && <AddBill accountId={accountId} onAdd={bills.add} onClose={onCloseAdding} />}
    </>
  );
}

import type { TransactionColumns, Transaction } from '../../types/transaction.types';
import { AccountDropdown } from '@/features/accounts/components/AccountDropdown';
import { PayeeDropdown } from '@/features/payees/components/PayeeDropdown';
import { CategoryDropdown } from '@/features/category/components/CategoryDropdown';
import { DateDropdown } from '@/components/common/pickers/DateDropdown';
import styles from './InlineEditor.module.css';

/** The columns edited with a picker, and the field its id goes in. */
const PICKERS = {
  accountName: { component: AccountDropdown, idKey: 'accountId' },
  payeeName: { component: PayeeDropdown, idKey: 'payeeId' },
  categoryName: { component: CategoryDropdown, idKey: 'categoryId' },
  date: { component: DateDropdown, idKey: 'date' },
} as const;

interface Props {
  col: TransactionColumns;
  txn: Transaction;
  onPick: (changes: Partial<Transaction>) => void;
  onBlur: (key: keyof Transaction, value: string) => void;
}

/** What a cell turns into once it is clicked: a picker, or a text field for the note. */
export function InlineEditor({ col, txn, onPick, onBlur }: Props) {
  const value = String(txn[col.key] ?? '');

  if (col.key in PICKERS) {
    const { component: Picker, idKey } = PICKERS[col.key as keyof typeof PICKERS];
    const pick = (id: string, name: string) => {
      const isClearingCategory = idKey === 'categoryId' && !id && !name;
      if ((!id || !name) && !isClearingCategory) return;
      onPick({ [idKey]: isClearingCategory ? null : id, [col.key]: isClearingCategory ? null : name });
    };
    return <Picker value={value} onClick={pick} autoFocus />;
  }

  return (
    <input
      type="text"
      defaultValue={value}
      placeholder={col.label}
      onBlur={(e) => onBlur(col.key, e.target.value)}
      className={styles.input}
      autoFocus
    />
  );
}

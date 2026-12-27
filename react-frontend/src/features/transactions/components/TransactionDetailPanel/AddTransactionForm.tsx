import { AccountDropdown } from '@/features/accounts/components/AccountDropdown';
import { PayeeDropdown } from '@/features/payees/components/PayeeDropdown';
import { DateDropdown } from '@/components/common/pickers/DateDropdown';
import { getTodaysDate } from '@/utils/date.utils';
import type { Transaction } from '../../types/transaction.types';
import { AmountHero } from './AmountHero';
import { CategoryField } from './CategoryField';
import parts from './PanelParts.module.css';
import styles from './AddTransactionForm.module.css';

export function AddTransactionForm({
  txn,
  onChange,
}: {
  txn: Transaction;
  onChange: (changes: Partial<Transaction>) => void;
}) {
  return (
    <div className={`${parts.body} ${parts.formBody}`}>
      <section className={parts.hero}>
        <AmountHero txn={txn} onChange={onChange} isNew />
      </section>

      <div className={styles.field}>
        <label className={styles.label}>Date</label>
        <DateDropdown value={txn.date || getTodaysDate()} onClick={(date) => onChange({ date })} variant="form" />
      </div>

      <div className={styles.field}>
        <label className={styles.label}>Payee</label>
        <PayeeDropdown value={txn.payeeName} onClick={(payeeId, payeeName) => onChange({ payeeId, payeeName })} variant="form" />
      </div>

      <div className={styles.field}>
        <label className={styles.label}>Category</label>
        <CategoryField txn={txn} variant="form" onChange={onChange} />
      </div>

      <div className={styles.field}>
        <label className={styles.label}>Account</label>
        <AccountDropdown value={txn.accountName} onClick={(accountId, accountName) => onChange({ accountId, accountName })} variant="form" />
      </div>

      <div className={styles.field}>
        <label className={styles.label}>Note</label>
        <input
          type="text"
          className={styles.textInput}
          placeholder="Add a note..."
          value={txn.note ?? ''}
          onChange={(event) => onChange({ note: event.target.value })}
        />
      </div>
    </div>
  );
}

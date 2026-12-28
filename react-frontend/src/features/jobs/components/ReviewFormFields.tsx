import { useMemo } from 'react';
import { useAppSelector } from '@/app/hooks';
import { Input, Options, Select } from '@/components/common';
import { choosableAccounts, choosableCategories, type ReviewForm } from '../reviewForm';
import styles from './ReviewFormFields.module.css';

interface Props {
  form: ReviewForm;
  onChange: (form: ReviewForm) => void;
  /** Bulk sets only payee and category; each message keeps its own amount, account and date. */
  bulk?: boolean;
}

export function ReviewFormFields({ form, onChange, bulk = false }: Props) {
  const accounts = useAppSelector((state) => state.accounts.allAccounts);
  const categories = useAppSelector((state) => state.categories.allCategories);
  const payees = useAppSelector((state) => state.payees.allPayees);
  const set = (patch: Partial<ReviewForm>) => onChange({ ...form, ...patch });
  const payeeNames = useMemo(
    () => payees.filter((p) => !p.deleted && !p.transferAccountId).map((p) => p.name),
    [payees],
  );

  return (
    <div className={styles.form}>
      <label className={styles.field}>
        <span>Payee</span>
        <Input
          list="review-payees"
          value={form.payeeName}
          onChange={(event) => set({ payeeName: event.target.value })}
        />
        <datalist id="review-payees">
          {payeeNames.map((name) => (
            <option key={name} value={name} />
          ))}
        </datalist>
      </label>
      <label className={styles.field}>
        <span>Category</span>
        <Select value={form.categoryId} onChange={(event) => set({ categoryId: event.target.value })}>
          <option value="">Choose…</option>
          <Options items={choosableCategories(categories)} />
        </Select>
      </label>
      {!bulk && (
        <>
          <label className={styles.field}>
            <span>Account</span>
            <Select value={form.accountId} onChange={(event) => set({ accountId: event.target.value })}>
              <option value="">Choose…</option>
              {choosableAccounts(accounts).map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name}
                  {a.suffix ? ` ··${a.suffix}` : ''}
                </option>
              ))}
            </Select>
          </label>
          <label className={styles.field}>
            <span>Amount in INR</span>
            <Input inputMode="decimal" value={form.amount} onChange={(event) => set({ amount: event.target.value })} />
          </label>
          <label className={styles.field}>
            <span>Money</span>
            <Select
              value={form.direction}
              onChange={(event) => set({ direction: event.target.value as ReviewForm['direction'] })}
            >
              <option value="debit">Went out</option>
              <option value="credit">Came in</option>
            </Select>
          </label>
          <label className={styles.field}>
            <span>Date</span>
            <Input type="date" value={form.date} onChange={(event) => set({ date: event.target.value })} />
          </label>
        </>
      )}
    </div>
  );
}

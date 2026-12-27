import { useCanEdit } from '@/features/sharing/useCanEdit';
import { useState } from 'react';
import { Button } from '@/components/common';
import { formatCurrency } from '@/utils/format';
import type { Account } from '../types/account.types';
import { useAssetValues } from '../useAssetValues';
import styles from './AssetValues.module.css';

const today = () => {
  const d = new Date();
  return new Date(d.getTime() - d.getTimezoneOffset() * 60000).toISOString().slice(0, 10);
};
const day = (value: string) =>
  new Date(value + 'T00:00:00').toLocaleDateString('en-IN', { day: 'numeric', month: 'short', year: 'numeric' });
const signed = (n: number) => `${n > 0 ? '+' : n < 0 ? '−' : ''}${formatCurrency(Math.abs(n))}`;

/** Dated values of an asset, apart from the money moved in and out. */
export function AssetValues({ account, onSaved }: { account: Account; onSaved: () => void }) {
  const canEdit = useCanEdit();
  const { values, busy, error, save, retry } = useAssetValues(account.id ?? '', account.balance ?? 0, onSaved);
  const [date, setDate] = useState(today);
  const [amount, setAmount] = useState('');
  const [all, setAll] = useState(false);
  const valid = /^\d+(\.\d{1,2})?$/.test(amount) && /^\d{4}-\d{2}-\d{2}$/.test(date) && date <= today();
  const moneyIn = account.balance ?? 0;
  const current = account.value ?? moneyIn;
  const submit = async () => {
    if (valid && (await save(date, Number(amount)))) setAmount('');
  };
  return (
    <section className={styles.card} aria-label="Value">
      <div className={styles.row}>
        <strong>Value</strong>
        {account.value !== undefined && (
          <span>
            {formatCurrency(moneyIn)} moved in · {signed(current - moneyIn)} change in value
          </span>
        )}
      </div>
      {canEdit && (
        <>
          <small>
            Update this when the asset's worth changes. It counts in net worth, never as income, spending or money to
            assign.
          </small>
          <div className={styles.row}>
            <label>
              Worth ₹ <input inputMode="decimal" value={amount} onChange={(e) => setAmount(e.target.value)} />
            </label>
            <label>
              At the end of <input type="date" max={today()} value={date} onChange={(e) => setDate(e.target.value)} />
            </label>
            <Button size="sm" variant="secondary" disabled={busy || !valid} onClick={() => void submit()}>
              {values?.some((v) => v.asOf === date) ? 'Replace value' : 'Save value'}
            </Button>
          </div>
        </>
      )}
      {(all ? values : values?.slice(0, 3))?.map((v, i) => (
        <div key={v.asOf} className={`${styles.row} ${styles.entry}`}>
          <span>{day(v.asOf)}</span>
          <span>{formatCurrency(v.value)}</span>
          <small>{i === (values?.length ?? 0) - 1 ? 'First value' : `${signed(v.change)} since the last`}</small>
          {canEdit && (
            <Button size="sm" variant="ghost" disabled={busy} onClick={() => void save(v.asOf, null)}>
              Remove
            </Button>
          )}
        </div>
      ))}
      {(values?.length ?? 0) > 3 && (
        <button type="button" className={styles.more} onClick={() => setAll(!all)}>
          {all ? 'Show fewer' : `Show all ${values?.length} values`}
        </button>
      )}
      {error && (
        <span role="alert">
          {error} <button onClick={retry}>Retry</button>
        </span>
      )}
    </section>
  );
}

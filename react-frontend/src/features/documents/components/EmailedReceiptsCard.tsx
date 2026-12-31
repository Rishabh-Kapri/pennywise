import { useCallback, useEffect, useRef, useState } from 'react';
import { useAppSelector } from '@/app/hooks';
import { Button, Select } from '@/components/common';
import { useCanEdit } from '@/features/sharing/useCanEdit';
import { rupees } from '@/features/transactions/split';
import { useReloadOn } from '@/hooks/useReloadOn';
import { apiClient, errorMessage } from '@/utils';
import { shortDay } from '@/utils/date.utils';
import { boughtText, EMAILED_INTRO, EMAILED_TITLE, type EmailedReceipt } from '../reading';
import styles from './ReceiptAutomationCard.module.css';

/** Receipts from email that wait for their payment. Hidden when there are none. */
export function EmailedReceiptsCard({ onAttached }: { onAttached: () => void }) {
  const canEdit = useCanEdit();
  const budgetId = useAppSelector((state) => state.budgets.selectedBudget?.id);
  const [receipts, setReceipts] = useState<EmailedReceipt[]>([]);
  const [picked, setPicked] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const request = useRef(0);

  const load = useCallback(async () => {
    const id = ++request.current;
    const list = await apiClient.get<EmailedReceipt[]>('emailed-receipts').catch(() => null);
    if (list && id === request.current) setReceipts(list); // else the documents below still work
  }, []);
  useEffect(() => {
    setReceipts([]);
    if (budgetId) void load();
  }, [budgetId, load]);
  useReloadOn(useAppSelector((state) => state.jobs.receiptVersion), load, 500);

  const act = async (work: () => Promise<unknown>, done?: () => void) => {
    setBusy(true);
    setError('');
    try {
      await work();
      done?.();
    } catch (err) {
      setError(errorMessage(err, "Couldn't do that. Try again."));
    } finally {
      await load();
      setBusy(false);
    }
  };

  if (receipts.length === 0) return null;
  return (
    <section className={styles.card} aria-label={EMAILED_TITLE}>
      <h3 className={styles.title}>{EMAILED_TITLE}</h3>
      <p className={styles.text}>{EMAILED_INTRO}</p>
      <ul className={styles.receipts}>
        {receipts.map(({ id, shop, date, amount, items, payments }) => {
          const payment = picked[id] ?? payments[0]?.id;
          return (
            <li key={id} className={styles.row}>
              <div>
                <div>
                  {shop || 'A shop'} · {rupees(amount)}
                </div>
                <p className={styles.text}>
                  {shortDay(date)} · {boughtText(items)}
                </p>
              </div>
              {canEdit && (
                <div className={styles.answer}>
                  {payments.length > 0 && (
                    <>
                      <Select
                        aria-label={`Payment for ${shop}`}
                        value={payment}
                        onChange={(event) => setPicked({ ...picked, [id]: event.target.value })}>
                        {payments.map((p) => (
                          <option key={p.id} value={p.id}>
                            {p.payee || 'No payee'} · {rupees(p.amount)} · {shortDay(p.date)}
                          </option>
                        ))}
                      </Select>
                      <Button
                        variant="secondary"
                        size="sm"
                        disabled={busy}
                        onClick={() =>
                          void act(() => apiClient.post(`emailed-receipts/${id}/attach`, { transactionId: payment }), onAttached)
                        }>
                        Attach
                      </Button>
                    </>
                  )}
                  <Button variant="ghost" size="sm" disabled={busy} onClick={() => void act(() => apiClient.delete(`emailed-receipts/${id}`))}>
                    Dismiss
                  </Button>
                </div>
              )}
            </li>
          );
        })}
      </ul>
      {error && (
        <p className={styles.error} role="alert">
          {error}
        </p>
      )}
    </section>
  );
}

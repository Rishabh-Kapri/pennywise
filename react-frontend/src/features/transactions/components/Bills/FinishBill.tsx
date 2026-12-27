import { useState } from 'react';
import { useAppSelector } from '@/app/hooks';
import { Button, Field, InputField, Modal, Options, Select } from '@/components/common';
import { choosableCategories } from '@/features/jobs/reviewForm';
import { toast } from '@/utils';
import { formatBudgetAmount } from '@/utils/format';
import { billForm, billSplit, finishBill, type Bill, type BillForm } from '../../bill';
import { BillPicture } from './BillPicture';
import { paidFrom } from './paidFrom';
import type { Bills } from './useBills';
import parts from './BillParts.module.css';
import styles from './FinishBill.module.css';

const shortDate = (date: string) =>
  new Date(`${date}T00:00:00`).toLocaleDateString('en-IN', { day: 'numeric', month: 'short', year: 'numeric' });

/** What was read off a bill, to check and complete, beside the bill itself. */
export function FinishBill({ bill, bills, onClose }: { bill: Bill; bills: Bills; onClose: () => void }) {
  const accounts = paidFrom(useAppSelector((state) => state.accounts.allAccounts));
  const categories = choosableCategories(useAppSelector((state) => state.categories.allCategories));
  const [form, setForm] = useState<BillForm>(() => billForm(bill));
  const [busy, setBusy] = useState(false);
  const set = (patch: Partial<BillForm>) => setForm((current) => ({ ...current, ...patch }));
  const split = billSplit(bill, form);

  const run = async (work: Promise<boolean>) => {
    setBusy(true);
    if (await work) onClose();
    else setBusy(false);
  };
  const add = () => {
    const body = finishBill(bill, form);
    if (typeof body === 'string') toast.warning(body);
    else void run(bills.finish(bill.id, body));
  };

  const discard = () => {
    if (window.confirm('Discard this bill? Its file is deleted too.')) void run(bills.clear(bill.id));
  };

  return (
    <Modal isOpen onClose={onClose} className={styles.wide}>
      <div className={parts.dialog} role="group" aria-label="Finish this bill">
        <header className={parts.dialogHeader}>
          <h2>Finish this bill</h2>
          <p>{bill.problem}</p>
        </header>
        <div className={styles.finish}>
          <BillPicture bill={bill} />
          <div className={styles.fields}>
            {!!bill.payments?.length && (
              <section className={styles.payments}>
                <h3>Is it one of these?</h3>
                <ul>
                  {bill.payments.map((payment) => (
                    <li key={payment.id}>
                      <div className={parts.text}>
                        <span>
                          {payment.payee || 'No payee'}, {formatBudgetAmount(payment.amount)}
                        </span>
                        <span className={parts.quiet}>
                          {shortDate(payment.date)}
                          {payment.hasDocuments && ' · has a receipt'}
                        </span>
                      </div>
                      <Button
                        variant="secondary"
                        size="sm"
                        disabled={busy}
                        onClick={() => void run(bills.finish(bill.id, { transactionId: payment.id }))}>
                        Attach here
                      </Button>
                    </li>
                  ))}
                </ul>
                <h3>Or add it as a new transaction</h3>
              </section>
            )}
            <InputField label="Paid to" value={form.payeeName} onChange={(e) => set({ payeeName: e.target.value })} />
            <div className={styles.pair}>
              <InputField
                label="Amount"
                inputMode="decimal"
                value={form.amount}
                onChange={(e) => set({ amount: e.target.value })}
              />
              <InputField label="Date" type="date" value={form.date} onChange={(e) => set({ date: e.target.value })} />
            </div>
            <Field label="Category">
              {(id) => (
                <Select id={id} value={form.categoryId} onChange={(e) => set({ categoryId: e.target.value })}>
                  <option value="">{split ? `Split over ${split.length} categories` : 'Choose a category'}</option>
                  <Options items={categories} />
                </Select>
              )}
            </Field>
            <Field label="Paid from">
              {(id) => (
                <Select id={id} value={form.accountId} onChange={(e) => set({ accountId: e.target.value })}>
                  <Options items={accounts} />
                </Select>
              )}
            </Field>
          </div>
        </div>
        <div className={parts.dialogActions}>
          <Button variant="ghost" disabled={busy} onClick={discard}>
            Discard
          </Button>
          <Button variant="ghost" disabled={busy} onClick={() => void run(bills.readAgain(bill.id))}>
            Read again
          </Button>
          <span className={styles.gap} />
          <Button variant="primary" disabled={busy} onClick={add}>
            Add transaction
          </Button>
        </div>
      </div>
    </Modal>
  );
}

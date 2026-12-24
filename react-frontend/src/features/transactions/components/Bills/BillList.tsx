import { useEffect, useState } from 'react';
import { CheckCircleIcon, LinkIcon, ReceiptIcon, XIcon } from '@phosphor-icons/react';
import { useNavigate } from 'react-router-dom';
import { useAppSelector } from '@/app/hooks';
import { Button, Field, Input, Modal, Select } from '@/components/common';
import { choosableCategories } from '@/features/jobs/reviewForm';
import { apiClient, toast } from '@/utils';
import { formatBudgetAmount } from '@/utils/format';
import { billForm, billSplit, billText, finishBill, type Bill, type BillForm } from '../../bill';
import { paidFrom } from './paidFrom';
import type { Bills } from './useBills';
import styles from './Bills.module.css';

const ICONS = { reading: ReceiptIcon, waiting: ReceiptIcon, added: CheckCircleIcon, matched: LinkIcon };
const shortDate = (date: string) =>
  new Date(`${date}T00:00:00`).toLocaleDateString('en-IN', { day: 'numeric', month: 'short', year: 'numeric' });

/** Bills being read, waiting to be finished, or just added. */
export function BillList({ bills }: { bills: Bills }) {
  const navigate = useNavigate();
  const [finishing, setFinishing] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const open = bills.bills.find((bill) => bill.id === finishing && bill.status === 'waiting');
  if (!bills.bills.length) return null;

  const run = async (work: Promise<boolean>) => {
    setBusy(true);
    await work;
    setBusy(false);
  };

  return (
    <>
      <ul className={styles.list} aria-label="Bills">
        {bills.bills.map((bill) => {
          const { title, detail } = billText(bill);
          const Icon = ICONS[bill.status];
          return (
            <li key={bill.id} className={styles.row}>
              <Icon size={20} className={styles.icon} aria-hidden />
              <div className={styles.text}>
                <span>{title}</span>
                {detail && <span className={styles.quiet}>{detail}</span>}
              </div>
              {bill.status === 'waiting' && (
                <Button variant="secondary" size="sm" onClick={() => setFinishing(bill.id)}>
                  Finish
                </Button>
              )}
              {bill.status === 'matched' && (
                <Button variant="ghost" size="sm" disabled={busy} onClick={() => void run(bills.separate(bill.id))}>
                  Not this payment
                </Button>
              )}
              {bill.transaction && (
                <Button variant="secondary" size="sm" onClick={() => navigate(`/transactions/${bill.transaction?.id}`)}>
                  View
                </Button>
              )}
              {(bill.status === 'added' || bill.status === 'matched') && (
                <Button
                  variant="ghost"
                  size="sm"
                  aria-label={`Clear “${title}” from this list`}
                  disabled={busy}
                  onClick={() => void run(bills.clear(bill.id))}>
                  <XIcon size={14} />
                </Button>
              )}
            </li>
          );
        })}
      </ul>
      {open && <FinishBill key={open.id} bill={open} bills={bills} onClose={() => setFinishing(null)} />}
    </>
  );
}

function BillPicture({ bill }: { bill: Bill }) {
  const [url, setUrl] = useState<string | null>(null);
  useEffect(() => {
    let made: string | undefined;
    let gone = false;
    apiClient
      .fetchBlobUrl(`receipts/${bill.id}/file`)
      .then((next) => {
        if (gone) {
          URL.revokeObjectURL(next);
          return;
        }
        made = next;
        setUrl(next);
      })
      .catch(() => undefined);
    return () => {
      gone = true;
      if (made) URL.revokeObjectURL(made);
    };
  }, [bill.id]);
  if (!url) return <div className={styles.picture} />;
  return (
    <div className={styles.picture}>
      {bill.mimeType === 'application/pdf' ? <iframe src={url} title="The bill" /> : <img src={url} alt="The bill" />}
    </div>
  );
}

/** What was read off a bill, to check and complete, beside the bill itself. */
function FinishBill({ bill, bills, onClose }: { bill: Bill; bills: Bills; onClose: () => void }) {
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
      <div className={styles.dialog} role="group" aria-label="Finish this bill">
        <header className={styles.dialogHeader}>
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
                      <div className={styles.text}>
                        <span>
                          {payment.payee || 'No payee'}, {formatBudgetAmount(payment.amount)}
                        </span>
                        <span className={styles.quiet}>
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
            <Field label="Paid to">
              {(id) => <Input id={id} value={form.payeeName} onChange={(e) => set({ payeeName: e.target.value })} />}
            </Field>
            <div className={styles.pair}>
              <Field label="Amount">
                {(id) => (
                  <Input id={id} inputMode="decimal" value={form.amount} onChange={(e) => set({ amount: e.target.value })} />
                )}
              </Field>
              <Field label="Date">
                {(id) => <Input id={id} type="date" value={form.date} onChange={(e) => set({ date: e.target.value })} />}
              </Field>
            </div>
            <Field label="Category">
              {(id) => (
                <Select id={id} value={form.categoryId} onChange={(e) => set({ categoryId: e.target.value })}>
                  <option value="">{split ? `Split over ${split.length} categories` : 'Choose a category'}</option>
                  {categories.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name}
                    </option>
                  ))}
                </Select>
              )}
            </Field>
            <Field label="Paid from">
              {(id) => (
                <Select id={id} value={form.accountId} onChange={(e) => set({ accountId: e.target.value })}>
                  {accounts.map((a) => (
                    <option key={a.id} value={a.id}>
                      {a.name}
                    </option>
                  ))}
                </Select>
              )}
            </Field>
          </div>
        </div>
        <div className={styles.dialogActions}>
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

import { useState } from 'react';
import { CheckCircleIcon, LinkIcon, ReceiptIcon, XIcon } from '@phosphor-icons/react';
import { useNavigate } from 'react-router-dom';
import { Button } from '@/components/common';
import { billText } from '../../bill';
import { FinishBill } from './FinishBill';
import type { Bills } from './useBills';
import parts from './BillParts.module.css';
import styles from './BillList.module.css';

const ICONS = { reading: ReceiptIcon, waiting: ReceiptIcon, added: CheckCircleIcon, matched: LinkIcon };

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
              <div className={`${parts.text} ${styles.rowText}`}>
                <span>{title}</span>
                {detail && <span className={parts.quiet}>{detail}</span>}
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

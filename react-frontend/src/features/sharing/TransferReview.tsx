import { Button } from '@/components/common';
import styles from './components/Sharing.module.css';
import { useTransferReview } from './useTransferReview';

export function TransferReview() {
  const { pair, position, evidence, message, busy, empty, describe, next, review } = useTransferReview();
  return (
    <section className={styles.group}>
      <h3>Historical transfers</h3>
      <p className={styles.muted}>Find opposite amounts in different budget accounts up to three days apart.</p>
      <div className={styles.form}>
        <Button size="sm" variant="ghost" disabled={busy} onClick={() => review()}>
          {busy ? 'Checking…' : pair || empty ? 'Refresh matches' : 'Find transfers'}
        </Button>
      </div>
      <div role="status">{message} {empty && 'No possible transfers found.'}</div>
      {pair && (
        <div className={styles.notice}>
          <div className={styles.group}>
            <span className={styles.muted}>{position} · {evidence}{pair.ambiguous ? ' · Multiple possible matches' : ''}</span>
            <strong>₹{pair.amount} · {pair.debit.account} → {pair.credit.account}</strong>
            <span>Sent · {describe(pair.debit)}</span>
            <span>Received · {describe(pair.credit)}</span>
            <p className={styles.muted}>Linking keeps both entries, replaces their payees and clears categories and payer assignments. If only one entry counts toward the budget, it keeps its original budget impact.</p>
            <div className={styles.form}>
              <Button size="sm" disabled={busy} onClick={() => review('link')}>Confirm transfer</Button>
              <Button size="sm" variant="ghost" disabled={busy} onClick={() => review('separate')}>Keep separate</Button>
              {next && <Button size="sm" variant="ghost" disabled={busy} onClick={next}>Next</Button>}
            </div>
          </div>
        </div>
      )}
    </section>
  );
}

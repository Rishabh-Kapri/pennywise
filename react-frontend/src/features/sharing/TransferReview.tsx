import { ArrowsLeftRight } from '@phosphor-icons/react';
import { Checkbox, Button, Input } from '@/components/common';
import { Modal } from '@/components/common/Modal/Modal';
import styles from './components/Sharing.module.css';
import s from './TransferReview.module.css';
import { useTransferReview, amount, describe, evidence, explanation, pairKey } from './useTransferReview';

export function TransferReview() {
  const r = useTransferReview();
  return (
    <section className={styles.group}>
      <h3><ArrowsLeftRight size={20} aria-hidden="true" />Historical transfers</h3>
      <p className={styles.muted}>Compare opposite amounts in different accounts up to three days apart.</p>
      <div className={styles.form}>
        <Button size="sm" variant="secondary" onClick={() => void r.review()}>
          Review transfers
        </Button>
      </div>
      <Modal isOpen={r.open} onClose={r.close} className={s.modal}>
        <div className={s.panel}>
          <header>
            <strong>Historical transfers</strong>
            <Button size="sm" variant="ghost" disabled={r.busy} onClick={r.close}>
              Close
            </Button>
          </header>
          <Input
            placeholder="Search accounts, payees, amounts or dates"
            aria-label="Search transfers"
            value={r.query}
            disabled={r.busy}
            onChange={(e) => r.setQuery(e.target.value)}
          />
          <header>
            <small>
              {r.summary}
              {r.hidden ? ` · ${r.hidden} selected outside filter` : null}
            </small>
            <Button size="sm" variant="ghost" disabled={r.busy || !!r.count} onClick={() => void r.review()}>
              Refresh
            </Button>
          </header>
          <div role="status">{r.message}</div>
          <div className={s.list}>
            {r.visible.map((p) => (
              <label key={pairKey(p)} className={s.pair} aria-disabled={r.conflicts(p)}>
                <Checkbox
                  disabled={r.busy || r.conflicts(p)}
                  checked={r.checked(p)}
                  onChange={() => r.toggle(p)}
                />
                <div>
                  <header>
                    <strong>{amount(p)}</strong>
                    <small>
                      {p.ambiguous ? 'Multiple matches · ' : ''}
                      {evidence(p)}
                    </small>
                  </header>
                  <div className={s.entries}>
                    {[p.debit, p.credit].map((e, i) => (
                      <div key={e.id}>
                        <b>
                          {i ? 'To' : 'From'} · {e.account}
                        </b>
                        <small>{describe(e)}</small>
                      </div>
                    ))}
                  </div>
                </div>
              </label>
            ))}
          </div>
          <small>{explanation}</small>
          <footer>
            <Button size="sm" variant="ghost" disabled={r.busy || !r.count} onClick={r.clear}>
              Clear ({r.count})
            </Button>
            <Button
              size="sm"
              variant="secondary"
              disabled={r.busy || !r.count}
              onClick={() => void r.review('separate')}
            >
              Keep separate
            </Button>
            <Button size="sm" disabled={r.busy || !r.count} onClick={() => void r.review('link')}>
              Link selected ({r.count})
            </Button>
          </footer>
        </div>
      </Modal>
    </section>
  );
}

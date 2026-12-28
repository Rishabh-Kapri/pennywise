import { useRef } from 'react';
import { ClockCounterClockwise, X } from '@phosphor-icons/react';
import { useAppDispatch } from '../../../app/hooks';
import { fetchAllAccounts } from '../../accounts/store/accountSlice';
import { refreshSelectedCategoryGroups, fetchInflowAmount } from '../../category/store/categorySlice';
import { refreshTransactionList } from '../../transactions/store/transactionSlice';
import { useHistory } from '../useHistory';
import styles from './BudgetHistory.module.css';

export function BudgetHistory({ month }: { month: string }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const dispatch = useAppDispatch();
  const h = useHistory(() => {
    dispatch(refreshSelectedCategoryGroups());
    dispatch(fetchInflowAmount());
    // Undo can restore transactions too, which moves account balances.
    dispatch(fetchAllAccounts());
    dispatch(refreshTransactionList());
  }, month);
  return (
    <>
      <button
        className={styles.open}
        onClick={() => {
          dialog.current?.showModal();
          void h.load();
        }}
      >
        <ClockCounterClockwise size={18} />
        History
      </button>
      <dialog ref={dialog} aria-labelledby="budget-history" className={styles.panel}>
        <header>
          <h2 id="budget-history">Budget history</h2>
          <button disabled={h.busy} onClick={() => void h.load()}>
            Refresh
          </button>
          <button aria-label="Close history" onClick={() => dialog.current?.close()}>
            <X size={20} />
          </button>
        </header>
        <div className={styles.list}>
          {h.plan && (
            <article>
              <strong>{h.planTitle}</strong>
              {h.plan.revision > 0 && (
                <button onClick={h.togglePlan}>{h.showPlan ? 'Hide comparison' : 'Compare assignments'}</button>
              )}
              {h.showPlan && h.planLines.map((line, i) => <p key={i}>{line}</p>)}
              {h.plan.canWrite && (
                <button
                  disabled={h.busy}
                  onClick={() => {
                    if (window.confirm('Save current assignments as the original plan for ' + month + '?'))
                      void h.savePlan();
                  }}
                >
                  {h.plan.revision ? 'Replace original plan' : 'Save original plan'}
                </button>
              )}
            </article>
          )}
          {h.error && <p role="alert">{h.error}</p>}
          {!h.busy && !h.error && !h.items.length && (
            <p>New assignments, moves and transaction changes will appear here.</p>
          )}
          {h.items.map((item) => (
            <article key={item.id}>
              <strong>{item.title}</strong>
              <small>{item.detail}</small>
              {item.lines.map((line, i) => (
                <p key={i}>{line}</p>
              ))}
              {item.reversal ? (
                <section>
                  <strong>After undo</strong>
                  {item.reversal.map((line, i) => (
                    <p key={i}>{line}</p>
                  ))}
                  <button disabled={h.busy} onClick={() => void h.confirm()}>
                    Confirm undo
                  </button>
                  <button disabled={h.busy} onClick={h.cancel}>
                    Cancel
                  </button>
                </section>
              ) : (
                item.canUndo && (
                  <button disabled={h.busy} onClick={() => void h.review(item.id)}>
                    Preview undo
                  </button>
                )
              )}
            </article>
          ))}
          {h.busy && <p role="status">Loading…</p>}
          {h.more && (
            <button disabled={h.busy} onClick={() => void h.load(true)}>
              Older activity
            </button>
          )}
        </div>
      </dialog>
    </>
  );
}

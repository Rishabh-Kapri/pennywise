import { Fragment } from 'react';
import { CalendarX, CircleNotch, LinkSimple } from '@phosphor-icons/react';
import { Link } from 'react-router-dom';
import { Button, IconButton, Pill } from '@/components/common';
import { shortDay } from '../rowText';
import type { StatementLedgerTxn, StatementSectionReconciliation } from '../types/reconcile.types';
import { EmptyTab } from './EmptyTab';
import { RowPicker } from './LinkPanel';
import { Amount, PanelRow } from './RowCells';
import parts from './StatementParts.module.css';
import table from './StatementTable.module.css';
import styles from './LedgerOnlyTab.module.css';

interface LedgerOnlyTabProps {
  section: StatementSectionReconciliation;
  /** The transaction whose list of rows is open. */
  pickingFor: string | null;
  setPickingFor: (transactionId: string | null) => void;
  /** The transaction being set aside or put back. */
  moving: string | null;
  onSetAside: (transaction: StatementLedgerTxn, aside: boolean) => void;
  onLinkMany: (rowIds: string[], transactionIds: string[]) => Promise<void>;
}

function TransactionLink({ transaction }: { transaction: StatementLedgerTxn }) {
  return (
    <Link to={`/transactions/${transaction.id}`}>
      {transaction.payeeName || transaction.note || 'Open transaction'}
    </Link>
  );
}

/** The account's transactions that aren't on the statement, and the ones set aside from that list. */
export function LedgerOnlyTab(props: LedgerOnlyTabProps) {
  const { section, moving, onSetAside } = props;

  return (
    <>
      {section.ledgerOnly.length === 0 ? (
        <EmptyTab ok title="Nothing extra">
          Every transaction in this period appears on the statement.
        </EmptyTab>
      ) : (
        <LedgerTable {...props} />
      )}
      {section.setAside && section.setAside.length > 0 && (
        <details className={styles.setAside}>
          <summary>
            Set aside <span className={parts.count}>{section.setAside.length}</span>
            <span className={styles.setAsideHint}>not on this statement: another month's, or the wrong account</span>
          </summary>
          <ul>
            {section.setAside.map((t) => (
              <li key={t.id}>
                <span>{shortDay(t.date)}</span>
                <TransactionLink transaction={t} />
                <span className={parts.spacer} />
                <Amount value={t.amount} />
                <Button variant="link" disabled={moving === t.id} onClick={() => onSetAside(t, false)}>
                  Put back
                </Button>
              </li>
            ))}
          </ul>
        </details>
      )}
    </>
  );
}

function LedgerTable({ section, pickingFor, setPickingFor, moving, onSetAside, onLinkMany }: LedgerOnlyTabProps) {
  return (
    <>
      <p className={parts.muted}>
        These are in {section.accountName ?? 'this account'} for the statement's period but not on the statement. Each
        could be a duplicate, a pending charge, or filed under the wrong account. If one belongs to another month's
        statement, set it aside.
      </p>
      <div className={table.tableWrap}>
        <table className={table.table}>
          <thead>
            <tr>
              <th>Date</th>
              <th>Payee</th>
              <th>Category</th>
              <th className={table.num}>Amount</th>
              <th className={table.actionCell}>
                <span className={parts.srOnly}>Link or set aside</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {section.ledgerOnly.map((t) => {
              const isPicking = pickingFor === t.id;
              const isMoving = moving === t.id;
              const name = t.payeeName || 'this transaction';
              return (
                <Fragment key={t.id}>
                  <tr>
                    <td className={table.dateCell}>{shortDay(t.date)}</td>
                    <td>
                      <TransactionLink transaction={t} />
                      {t.status === 'UNAPPROVED' && <Pill className={parts.pillGap}>unapproved</Pill>}
                    </td>
                    <td>{t.categoryName ?? '—'}</td>
                    <td className={table.num}>
                      <Amount value={t.amount} />
                    </td>
                    <td className={table.actionCell}>
                      <div className={table.rowActionsQuiet}>
                        <IconButton
                          label={`Set ${name} aside: not on this statement`}
                          title="Not on this statement: it's another month's, or in the wrong account. Set it aside."
                          disabled={isMoving}
                          icon={isMoving ? <CircleNotch size={18} className={parts.spin} /> : <CalendarX size={18} />}
                          onClick={() => onSetAside(t, true)}
                        />
                        <IconButton
                          label={`Link ${name} to statement rows`}
                          aria-pressed={isPicking}
                          title="Link to rows on the statement"
                          aria-expanded={isPicking}
                          icon={<LinkSimple size={18} />}
                          onClick={() => setPickingFor(isPicking ? null : t.id)}
                        />
                      </div>
                    </td>
                  </tr>
                  {isPicking && (
                    <PanelRow colSpan={5}>
                      <RowPicker
                        txn={t}
                        rows={[...section.missing, ...(section.covered ?? [])]}
                        onLink={(rowIds) => onLinkMany(rowIds, [t.id])}
                        onCancel={() => setPickingFor(null)}
                      />
                    </PanelRow>
                  )}
                </Fragment>
              );
            })}
          </tbody>
        </table>
      </div>
    </>
  );
}

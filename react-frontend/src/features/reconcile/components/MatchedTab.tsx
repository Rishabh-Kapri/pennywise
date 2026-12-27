import { CircleNotch, LinkBreak, LinkSimple } from '@phosphor-icons/react';
import { Link } from 'react-router-dom';
import { IconButton, Pill } from '@/components/common';
import { formatDecimal } from '@/utils/format';
import type { OpenRows } from '../hooks/useOpenRows';
import {
  signedAmount,
  type StatementDifferenceRequest,
  type StatementLedgerTxn,
  type StatementMatch,
} from '../types/reconcile.types';
import { DifferenceForm } from './DifferenceForm';
import { EmptyTab } from './EmptyTab';
import { LinkCandidates } from './LinkPanel';
import { Amount, EditButton, PanelRow, RowBadges, RowDate } from './RowCells';
import { RowEditor } from './RowEditor';
import type { RowActions } from './SectionReconcile';
import parts from './StatementParts.module.css';
import table from './StatementTable.module.css';

interface MatchedTabProps {
  matched: StatementMatch[];
  candidates: StatementLedgerTxn[];
  open: OpenRows;
  actions: RowActions;
  /** The row being unlinked. */
  unlinking: string | null;
  onUnlink: (rowId: string) => void;
  onAddDifference: (rowId: string, body: StatementDifferenceRequest) => Promise<void>;
}

/** Rows paired with transactions, by the matcher or by hand. */
export function MatchedTab({ matched, ...props }: MatchedTabProps) {
  if (matched.length === 0) {
    return <EmptyTab title="Nothing matched yet">No statement row lines up with a transaction in this account.</EmptyTab>;
  }

  return (
    <div className={table.tableWrap}>
      <table className={table.table}>
        <thead>
          <tr>
            <th>Date</th>
            <th>On the statement</th>
            <th>In Pennywise</th>
            <th className={table.num}>Amount</th>
            <th className={table.actionCell}>
              <span className={parts.srOnly}>Unlink</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {matched.map((match) => (
            <MatchedRow key={match.row.id} match={match} {...props} />
          ))}
        </tbody>
      </table>
    </div>
  );
}

function MatchedRow({
  match,
  candidates,
  open,
  actions,
  unlinking,
  onUnlink,
  onAddDifference,
}: Omit<MatchedTabProps, 'matched'> & { match: StatementMatch }) {
  const { row, transaction, linked, difference } = match;
  const rows = [row, ...(match.otherRows ?? [])];
  const transactions = [transaction, ...(match.others ?? [])];
  const isLinking = open.linking === row.id;
  const isUnlinking = unlinking === row.id;

  return (
    <>
      <tr>
        <td className={table.dateCell}>
          <RowDate row={row} />
        </td>
        <td>
          <span className={table.description} title={row.rawDescription || row.description}>
            {row.description}
          </span>
          <div className={table.rowMeta}>
            <RowBadges
              row={row}
              onShowPage={actions.onShowPage}
              onShowLine={actions.onShowLine}
              onSetEMI={actions.onSetEMI}
            />
          </div>
          {match.otherRows?.map((other) => (
            <span key={other.id} className={table.linkedOther}>
              + {other.description} <Amount value={signedAmount(other)} />
            </span>
          ))}
        </td>
        <td>
          <Link to={`/transactions/${transaction.id}`}>
            {transaction.payeeName || transaction.note || 'Open transaction'}
          </Link>
          {match.dateDiffDays > 0 && (
            <Pill className={parts.pillGap}>
              {match.dateDiffDays} day{match.dateDiffDays === 1 ? '' : 's'} apart
            </Pill>
          )}
          {transaction.status === 'UNAPPROVED' && <Pill className={parts.pillGap}>unapproved</Pill>}
          {linked && <Pill className={parts.pillGap}>linked by you</Pill>}
          {match.others?.map((other) => (
            <span key={other.id} className={table.linkedOther}>
              + <Link to={`/transactions/${other.id}`}>{other.payeeName || other.note || 'Transaction'}</Link>{' '}
              {formatDecimal(other.amount)}
            </span>
          ))}
        </td>
        <td className={table.num}>
          <Amount value={rows.reduce((sum, r) => sum + signedAmount(r), 0)} />
          {match.kind === 'amount_differs' && !linked && (
            <Pill tone="warning" className={parts.pillGap} title="Close date and matching text, different amount">
              Pennywise has {formatDecimal(transaction.amount)}
            </Pill>
          )}
        </td>
        <td className={table.actionCell}>
          {!match.otherRows?.length && (
            <EditButton row={row} editing={open.editing === row.id} onToggle={open.toggleEdit} />
          )}
          {linked && difference ? (
            <IconButton
              label={`Link more transactions to ${row.description}`}
              aria-pressed={isLinking}
              title="Link more transactions"
              aria-expanded={isLinking}
              icon={<LinkSimple size={18} />}
              onClick={() => open.toggleLink(row.id)}
            />
          ) : null}
          {linked && (
            <IconButton
              label={`Unlink ${row.description}`}
              title="Unlink"
              disabled={isUnlinking}
              icon={isUnlinking ? <CircleNotch size={18} className={parts.spin} /> : <LinkBreak size={18} />}
              onClick={() => onUnlink(row.id)}
            />
          )}
        </td>
      </tr>
      {open.editing === row.id && (
        <PanelRow colSpan={5}>
          <RowEditor
            row={row}
            onSave={(edit) => actions.onEditRow(row.id, edit)}
            onRevert={() => actions.onRevertRow(row.id)}
            onCancel={() => open.toggleEdit(null)}
          />
        </PanelRow>
      )}
      {isLinking && (
        <PanelRow colSpan={5}>
          <LinkCandidates
            rows={rows}
            candidates={candidates}
            linked={transactions.reduce((sum, t) => sum + t.amount, 0)}
            onLink={(ids) => actions.onLink(row.id, ids)}
            onCancel={() => open.toggleLink(null)}
          />
        </PanelRow>
      )}
      {linked && difference && !isLinking ? (
        <PanelRow colSpan={5}>
          <DifferenceForm difference={difference} onAdd={(body) => onAddDifference(row.id, body)} />
        </PanelRow>
      ) : null}
    </>
  );
}

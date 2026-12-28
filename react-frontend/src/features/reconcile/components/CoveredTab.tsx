import { Fragment } from 'react';
import { LinkSimple } from '@phosphor-icons/react';
import { Button, IconButton } from '@/components/common';
import type { OpenRows } from '../hooks/useOpenRows';
import { signedAmount, type StatementLedgerTxn, type StatementRow } from '../types/reconcile.types';
import { LinkCandidates } from './LinkPanel';
import { Amount, PanelRow, RowDate } from './RowCells';
import type { RowActions } from './SectionReconcile';
import { PinnedBar } from './SelectionBar';
import bar from './SelectionBar.module.css';
import parts from './StatementParts.module.css';
import table from './StatementTable.module.css';

function instalmentText(emi: StatementRow['emi']) {
  if (emi?.part === 'conversion') return 'Converted to EMI';
  return emi?.number && emi.of ? `${emi.number} of ${emi.of}` : '—';
}

interface CoveredTabProps {
  rows: StatementRow[];
  candidates: StatementLedgerTxn[];
  open: OpenRows;
  actions: RowActions;
  /** Ids of the ticked rows. */
  picked: string[];
  setPicked: (rowIds: string[]) => void;
  linkingPicked: boolean;
  setLinkingPicked: (linking: boolean) => void;
  onLinkMany: (rowIds: string[], transactionIds: string[]) => Promise<void>;
}

/** EMI instalments, which pay off purchases already in the budget. */
export function CoveredTab({
  rows,
  candidates,
  open,
  actions,
  picked,
  setPicked,
  linkingPicked,
  setLinkingPicked,
  onLinkMany,
}: CoveredTabProps) {
  return (
    <>
      <p className={parts.muted}>
        EMI instalments on this statement. They pay off purchases already in your budget, so they aren't missing. EMI
        interest is listed under Missing as a charge. If a row isn't an instalment, choose Not an EMI and it will be
        matched like any purchase. If you track an EMI as its own transaction, link the row to it.
      </p>
      <div className={table.tableWrap}>
        <table className={table.table}>
          <thead>
            <tr>
              <th className={table.checkCell}>
                <span className={parts.srOnly}>Select</span>
              </th>
              <th>Date</th>
              <th>Statement text</th>
              <th>Instalment</th>
              <th className={table.num}>Amount</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {rows.map((r) => {
              const isPicked = picked.includes(r.id);
              const isLinking = open.linking === r.id;
              return (
                <Fragment key={r.id}>
                  <tr className={isPicked ? table.rowSelected : undefined}>
                    <td className={table.checkCell}>
                      <input
                        type="checkbox"
                        aria-label={`Select ${r.description}`}
                        checked={isPicked}
                        onChange={(e) => setPicked(e.target.checked ? [...picked, r.id] : picked.filter((x) => x !== r.id))}
                      />
                    </td>
                    <td className={table.dateCell}>
                      <RowDate row={r} />
                    </td>
                    <td>
                      <span className={table.description} title={r.rawDescription || r.description}>
                        {r.description}
                      </span>
                    </td>
                    <td className={table.dateCell}>{instalmentText(r.emi)}</td>
                    <td className={table.num}>
                      <Amount value={signedAmount(r)} />
                    </td>
                    <td className={table.num}>
                      <Button
                        variant="secondary"
                        title="Move it to matching: it's a purchase, not an EMI instalment"
                        onClick={() => void actions.onSetEMI(r.id, false)}
                      >
                        Not an EMI
                      </Button>
                      <IconButton
                        label={`Link ${r.description} to a transaction`}
                        aria-pressed={isLinking}
                        title="Link to a transaction already in Pennywise"
                        aria-expanded={isLinking}
                        icon={<LinkSimple size={18} />}
                        onClick={() => open.toggleLink(r.id)}
                      />
                    </td>
                  </tr>
                  {isLinking && (
                    <PanelRow colSpan={6}>
                      <LinkCandidates
                        rows={[r]}
                        candidates={candidates}
                        onLink={(ids) => actions.onLink(r.id, ids)}
                        onCancel={() => open.toggleLink(null)}
                      />
                    </PanelRow>
                  )}
                </Fragment>
              );
            })}
          </tbody>
        </table>
      </div>
      {picked.length > 0 && (
        <PinnedBar>
          <span>
            {picked.length} EMI line{picked.length === 1 ? '' : 's'} selected
          </span>
          <span className={parts.spacer} />
          <Button variant="ghost" onClick={() => setPicked([])}>
            Clear
          </Button>
          <Button variant="primary" onClick={() => setLinkingPicked(!linkingPicked)}>
            <LinkSimple size={18} /> Link to one transaction
          </Button>
          {linkingPicked && (
            <div className={bar.barPanel}>
              <LinkCandidates
                compact
                rows={rows.filter((r) => picked.includes(r.id))}
                candidates={candidates}
                onLink={(ids) => onLinkMany(picked, ids)}
                onCancel={() => setLinkingPicked(false)}
              />
            </div>
          )}
        </PinnedBar>
      )}
    </>
  );
}

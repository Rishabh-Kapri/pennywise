import { Checkbox } from '@/components/common';
import { useMemo } from 'react';
import { useAppSelector } from '@/app/hooks';
import { useStable } from '@/hooks/useStable';
import type { MissingRows } from '../hooks/useMissingRows';
import type { OpenRows } from '../hooks/useOpenRows';
import type { StatementLedgerTxn, StatementRow } from '../types/reconcile.types';
import { EmptyTab } from './EmptyTab';
import { LinkCandidates } from './LinkPanel';
import { MissingRow } from './MissingRow';
import type { RowActions } from './SectionReconcile';
import { SelectionBar } from './SelectionBar';
import parts from './StatementParts.module.css';
import table from './StatementTable.module.css';

interface MissingTabProps {
  rows: StatementRow[];
  missing: MissingRows;
  candidates: StatementLedgerTxn[];
  open: OpenRows;
  actions: RowActions;
  linkingSelected: boolean;
  setLinkingSelected: (linking: boolean) => void;
  onLinkMany: (rowIds: string[], transactionIds: string[]) => Promise<void>;
}

/** Rows on the statement with no transaction, to add or link. */
export function MissingTab({
  rows,
  missing,
  candidates,
  open,
  actions,
  linkingSelected,
  setLinkingSelected,
  onLinkMany,
}: MissingTabProps) {
  const categories = useAppSelector((state) => state.categories.allCategories);
  // the picker shows a category by name; drafts hold its id
  const categoryNames = useMemo(() => new Map(categories.map((c) => [c.id, c.name])), [categories]);

  // the same functions every render, so ticking a row doesn't re-render the others
  const editRow = useStable(actions.onEditRow);
  const revertRow = useStable(actions.onRevertRow);
  const link = useStable(actions.onLink);
  const setEMI = useStable(actions.onSetEMI);
  const showPage = useStable((page: number) => actions.onShowPage?.(page));
  const showLine = useStable((line: number) => actions.onShowLine?.(line));

  if (rows.length === 0) {
    return (
      <EmptyTab ok title="Nothing is missing">
        Every row on the statement has a matching transaction.
      </EmptyTab>
    );
  }

  const { selected } = missing;
  return (
    <>
      <p className={parts.muted}>
        These are on the statement but not in Pennywise. Tick the ones to add; they're created unapproved so you can
        review them.
      </p>
      <div className={table.tableWrap}>
        <table className={`${table.table} ${table.missingTable}`}>
          <colgroup>
            <col className={table.colCheck} />
            <col className={table.colDate} />
            <col />
            <col className={table.colPayee} />
            <col className={table.colCategory} />
            <col className={table.colAmount} />
            <col className={table.colActions} />
          </colgroup>
          <thead>
            <tr>
              <th className={table.checkCell}>
                <Checkbox
                  aria-label="Select all missing rows"
                  checked={missing.allSelected}
                  onChange={missing.toggleAll}
                />
              </th>
              <th>Date</th>
              <th>On the statement</th>
              <th>Payee</th>
              <th>Category</th>
              <th className={table.num}>Amount</th>
              <th className={table.actionCell}>
                <span className={parts.srOnly}>Note, correct or link</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {rows.map((row) => {
              const draft = missing.draftOf(row.id);
              return (
                <MissingRow
                  key={row.id}
                  row={row}
                  draft={draft}
                  categoryLabel={categoryNames.get(draft.categoryId) ?? ''}
                  noting={open.noting === row.id}
                  editing={open.editing === row.id}
                  linking={open.linking === row.id}
                  candidates={candidates}
                  onUpdate={missing.update}
                  onToggleNote={open.toggleNote}
                  onToggleEdit={open.toggleEdit}
                  onToggleLink={open.toggleLink}
                  onEditRow={editRow}
                  onRevertRow={revertRow}
                  onLink={link}
                  onShowPage={actions.onShowPage && showPage}
                  onShowLine={actions.onShowLine && showLine}
                  onSetEMI={setEMI}
                />
              );
            })}
          </tbody>
        </table>
      </div>
      {selected.length > 0 && (
        <SelectionBar
          missing={missing}
          rowCount={rows.length}
          onToggleLinking={() => setLinkingSelected(!linkingSelected)}
          linkPanel={
            linkingSelected && (
              <LinkCandidates
                compact
                rows={selected}
                candidates={candidates}
                onLink={(ids) =>
                  onLinkMany(
                    selected.map((r) => r.id),
                    ids,
                  )
                }
                onCancel={() => setLinkingSelected(false)}
              />
            )
          }
        />
      )}
    </>
  );
}

import { memo } from 'react';
import { LinkSimple, NotePencil } from '@phosphor-icons/react';
import { IconButton } from '@/components/common';
import { CategoryDropdown } from '@/features/category/components/CategoryDropdown';
import { PayeeDropdown } from '@/features/payees/components/PayeeDropdown';
import type { RowDraft } from '../hooks/useMissingRows';
import {
  signedAmount,
  type StatementLedgerTxn,
  type StatementRow,
  type StatementRowEdit,
} from '../types/reconcile.types';
import { LinkCandidates } from './LinkPanel';
import { Amount, EditButton, PanelRow, RowBadges, RowDate } from './RowCells';
import { RowEditor } from './RowEditor';
import table from './StatementTable.module.css';

/**
 * One missing row with its pickers and the panels it opens. Memoised: a CSV
 * can have hundreds of rows, and ticking one or typing a note shouldn't
 * re-render every row's payee and category pickers.
 */
export const MissingRow = memo(function MissingRow({
  row,
  draft: d,
  categoryLabel,
  noting,
  editing,
  linking,
  candidates,
  onUpdate,
  onToggleNote,
  onToggleEdit,
  onToggleLink,
  onEditRow,
  onRevertRow,
  onLink,
  onShowPage,
  onShowLine,
  onSetEMI,
}: {
  row: StatementRow;
  draft: RowDraft;
  categoryLabel: string;
  noting: boolean;
  editing: boolean;
  linking: boolean;
  candidates: StatementLedgerTxn[];
  onUpdate: (rowId: string, patch: Partial<RowDraft>) => void;
  onToggleNote: (rowId: string | null) => void;
  onToggleEdit: (rowId: string | null) => void;
  onToggleLink: (rowId: string | null) => void;
  onEditRow: (rowId: string, edit: StatementRowEdit) => Promise<void>;
  onRevertRow: (rowId: string) => Promise<void>;
  onLink: (rowId: string, transactionIds: string[]) => Promise<void>;
  onShowPage?: (page: number) => void;
  onShowLine?: (line: number) => void;
  onSetEMI: (rowId: string, emi: boolean | null) => Promise<void>;
}) {
  return (
    <>
      <tr className={d.selected ? table.rowSelected : undefined}>
        <td className={table.checkCell}>
          <input
            type="checkbox"
            aria-label={`Select ${row.description}`}
            checked={d.selected}
            onChange={(e) => onUpdate(row.id, { selected: e.target.checked })}
          />
        </td>
        <td className={table.dateCell}>
          <RowDate row={row} />
        </td>
        <td className={table.textCell}>
          <span className={table.rowTitle} title={row.rawDescription || row.description}>
            {row.description}
          </span>
          <div className={table.rowMeta}>
            <RowBadges row={row} onShowPage={onShowPage} onShowLine={onShowLine} onSetEMI={onSetEMI} />
            {row.directionCorrected && (
              <span title="The running balance showed debit and credit were reversed">direction fixed</span>
            )}
            {row.suggestedPayeeName && (
              <span title="The payee and category you chose for this line on an earlier statement">
                filled from last time
              </span>
            )}
            {d.note && !noting && (
              <button type="button" className={table.metaNote} onClick={() => onToggleNote(row.id)}>
                “{d.note}”
              </button>
            )}
          </div>
        </td>
        <td className={table.payeeCell}>
          <PayeeDropdown
            variant="form"
            value={d.payeeName}
            placeholder="Choose a payee"
            onClick={(_, name) => onUpdate(row.id, { payeeName: name })}
            onCreate={(name) => onUpdate(row.id, { payeeName: name })}
          />
        </td>
        <td className={table.categoryCell}>
          <CategoryDropdown
            variant="form"
            value={categoryLabel}
            placeholder="Choose a category"
            onClick={(id) => onUpdate(row.id, { categoryId: id })}
          />
        </td>
        <td className={`${table.num} ${table.amountCell}`}>
          <Amount value={signedAmount(row)} />
        </td>
        <td className={table.actionCell}>
          <div className={table.rowActionsQuiet}>
            <IconButton
              label={`Note for ${row.description}`}
              aria-pressed={noting || Boolean(d.note)}
              title={d.note ? 'Change the note' : 'Add a note'}
              aria-expanded={noting}
              icon={<NotePencil size={18} />}
              onClick={() => onToggleNote(row.id)}
            />
            <EditButton row={row} editing={editing} onToggle={onToggleEdit} />
            <IconButton
              label={`Link ${row.description} to a transaction`}
              aria-pressed={Boolean(linking)}
              title="Link to a transaction already in Pennywise"
              aria-expanded={linking}
              icon={<LinkSimple size={18} />}
              onClick={() => onToggleLink(row.id)}
            />
          </div>
        </td>
      </tr>
      {noting && (
        <tr className={table.noteRow}>
          <td />
          <td />
          <td colSpan={5}>
            <input
              className={table.noteField}
              value={d.note}
              placeholder="Add a note for this transaction, then press Enter"
              aria-label={`Note for ${row.description}`}
              autoFocus
              onChange={(e) => onUpdate(row.id, { note: e.target.value })}
              onKeyDown={(e) => {
                if (e.key === 'Enter' || e.key === 'Escape') onToggleNote(null);
              }}
            />
          </td>
        </tr>
      )}
      {editing && (
        <PanelRow colSpan={7}>
          <RowEditor
            row={row}
            onSave={(edit) => onEditRow(row.id, edit)}
            onRevert={() => onRevertRow(row.id)}
            onCancel={() => onToggleEdit(null)}
          />
        </PanelRow>
      )}
      {linking && (
        <PanelRow colSpan={7}>
          <LinkCandidates
            rows={[row]}
            candidates={candidates}
            onLink={(ids) => onLink(row.id, ids)}
            onCancel={() => onToggleLink(null)}
          />
        </PanelRow>
      )}
    </>
  );
});

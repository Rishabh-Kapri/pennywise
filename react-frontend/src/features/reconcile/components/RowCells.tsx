import type { ReactNode } from 'react';
import { FileMagnifyingGlass, PencilSimple } from '@phosphor-icons/react';
import { IconButton, Pill } from '@/components/common';
import { formatPoints } from '@/utils/format';
import { shortDay, signedText } from '../rowText';
import { signedAmount, type StatementRow } from '../types/reconcile.types';
import parts from './StatementParts.module.css';
import table from './StatementTable.module.css';

/** The pieces the tabs' tables share. */

export function Amount({ value }: { value: number }) {
  return <span className={value < 0 ? parts.outflow : parts.inflow}>{signedText(value)}</span>;
}

/** The row's date, with the time under it when the statement printed one. */
export function RowDate({ row }: { row: StatementRow }) {
  return (
    <>
      {shortDay(row.date)}
      {row.time && <span className={table.rowTime}>{row.time}</span>}
    </>
  );
}

const CHARGE_BADGES: Record<string, string> = { tax: 'tax', interest: 'interest', fee: 'fee' };

export function RowBadges({
  row,
  onShowPage,
  onShowLine,
  onSetEMI,
}: {
  row: StatementRow;
  onShowPage?: (page: number) => void;
  onShowLine?: (line: number) => void;
  onSetEMI?: (rowId: string, emi: boolean | null) => Promise<void>;
}) {
  return (
    <>
      {row.edited && (
        <Pill
          tone="accent"
          className={parts.pillGap}
          title={`Read as "${row.edited.description}", ${signedText(signedAmount(row.edited))} on ${shortDay(row.edited.date)}`}
        >
          corrected
        </Pill>
      )}
      {row.emiOverride === false && onSetEMI ? (
        <button
          type="button"
          className={table.pageButton}
          title="You said this isn't an EMI instalment. Undo puts it back under Covered by EMI."
          onClick={() => void onSetEMI(row.id, null)}
        >
          not an EMI · Undo
        </button>
      ) : null}
      {onShowPage && row.page ? (
        <button
          type="button"
          className={table.pageButton}
          title="Show this page of the PDF"
          onClick={() => onShowPage(row.page!)}
        >
          <FileMagnifyingGlass size={13} />
          p. {row.page}
        </button>
      ) : null}
      {onShowLine && row.line ? (
        <button
          type="button"
          className={table.pageButton}
          title="Show this line of the CSV"
          onClick={() => onShowLine(row.line!)}
        >
          <FileMagnifyingGlass size={13} />
          line {row.line}
        </button>
      ) : null}
      {row.valueDateMismatch && row.valueDate && (
        <Pill
          tone="warning"
          className={parts.pillGap}
          title="The value date printed in the narration is days away from the row's date"
        >
          value date {shortDay(row.valueDate)}
        </Pill>
      )}
      {row.chargeKind && (
        <Pill tone="warning" className={parts.pillGap}>
          {CHARGE_BADGES[row.chargeKind]}
        </Pill>
      )}
      {row.rewardPoints ? (
        <Pill className={parts.pillGap} title="Reward points the statement printed for this row">
          {formatPoints(row.rewardPoints)}
        </Pill>
      ) : null}
      {row.reference && <Pill className={parts.pillGap}>Ref {row.reference}</Pill>}
    </>
  );
}

/** What a row opened, across the whole table under it. */
export function PanelRow({ colSpan, children }: { colSpan: number; children: ReactNode }) {
  return (
    <tr className={table.linkRow}>
      <td colSpan={colSpan}>{children}</td>
    </tr>
  );
}

export function EditButton({ row, editing, onToggle }: { row: StatementRow; editing: boolean; onToggle: (id: string) => void }) {
  return (
    <IconButton
      label={`Correct ${row.description}`}
      aria-pressed={editing}
      title="Correct this row: it was read wrong"
      aria-expanded={editing}
      icon={<PencilSimple size={17} />}
      onClick={() => onToggle(row.id)}
    />
  );
}

import { CaretDown, CheckCircle, PencilSimpleLine } from '@phosphor-icons/react';
import { IconButton } from '@/components/common';
import type { CipherPrediction } from '@/features/transactions/types/transaction.types';
import { formatDay } from './formatDay';
import { HistoryDetails } from './HistoryDetails';
import { formatPercent, type PredictionSource } from './predictions';
import { SourceTag } from './SourceTag';
import { StatusPill } from './StatusPill';
import styles from './HistoryTable.module.css';

export type HistoryRow = CipherPrediction & {
  source: PredictionSource;
  payee?: string;
  category?: string;
  actualPayee?: string | null;
  actualCategory?: string | null;
  changed: boolean;
};

function Row({ row, expanded, onToggle }: { row: HistoryRow; expanded: boolean; onToggle: () => void }) {
  return (
    <>
      <tr className={`${styles.row} ${expanded ? styles.rowExpanded : ''}`} onClick={onToggle}>
        <td className={styles.muted}>{formatDay(row.createdAt)}</td>
        <td>
          <SourceTag source={row.source} />
        </td>
        <td className={styles.truncate}>{row.payee ?? <span className={styles.muted}>—</span>}</td>
        <td className={styles.truncate}>{row.category ?? <span className={styles.muted}>—</span>}</td>
        <td className={styles.numeric}>{formatPercent(row.payeeConfidence)}</td>
        <td>
          {row.changed ? (
            <StatusPill tone="warning">
              <PencilSimpleLine size={12} weight="bold" aria-hidden="true" />
              Corrected
            </StatusPill>
          ) : (
            <StatusPill tone="good">
              <CheckCircle size={12} weight="fill" aria-hidden="true" />
              Kept
            </StatusPill>
          )}
        </td>
        <td className={styles.expandCell}>
          <IconButton
            label={expanded ? 'Hide details' : 'Show details'}
            size="sm"
            className={styles.expandButton}
            aria-expanded={expanded}
            icon={<CaretDown size={14} weight="bold" />}
            onClick={(event) => {
              event.stopPropagation();
              onToggle();
            }}
          />
        </td>
      </tr>
      {expanded && (
        <tr className={styles.detailsRow}>
          <td colSpan={7}>
            <HistoryDetails row={row} />
          </td>
        </tr>
      )}
    </>
  );
}

interface Props {
  rows: HistoryRow[];
  expandedId: string | null;
  onExpand: (id: string | null) => void;
}

export function HistoryTable({ rows, expandedId, onExpand }: Props) {
  return (
    <div className={styles.tableWrap}>
      <table className={styles.table}>
        <thead>
          <tr>
            <th>Date</th>
            <th>Source</th>
            <th>Payee</th>
            <th>Category</th>
            <th className={styles.numeric}>Confidence</th>
            <th>Result</th>
            <th aria-label="Details" />
          </tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <Row
              key={row.id}
              row={row}
              expanded={expandedId === row.id}
              onToggle={() => onExpand(expandedId === row.id ? null : row.id)}
            />
          ))}
        </tbody>
      </table>
    </div>
  );
}

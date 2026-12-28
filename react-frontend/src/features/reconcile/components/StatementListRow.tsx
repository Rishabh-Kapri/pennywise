import { ArrowClockwise, CaretRight, CheckCircle, FilePdf, Trash, WarningCircle } from '@phosphor-icons/react';
import { IconButton } from '@/components/common';
import type { Account } from '@/features/accounts/types/account.types';
import { statementProgressLabel } from '../hooks/useStatements';
import { longDate, statementIdentity } from '../statementIdentity';
import type { StatementImport, StatementProgress } from '../types/reconcile.types';
import { ReadingProgress } from './ReadingProgress';
import { StatementIdentity } from './StatementIdentity';
import parts from './StatementParts.module.css';
import styles from './StatementListRow.module.css';

/** "3 missing · 1 not on statement", or '' when there's nothing to do. */
function leftToDo({ unmapped, missing, ledgerOnly }: StatementProgress): string {
  return [
    unmapped > 0 && `${unmapped === 1 ? 'account' : `${unmapped} accounts`} to choose`,
    missing > 0 && `${missing} missing`,
    ledgerOnly > 0 && `${ledgerOnly} not on statement`,
  ]
    .filter(Boolean)
    .join(' · ');
}

export interface StatementActions {
  onSelect: (statementId: string) => void;
  onRetry: (imp: StatementImport) => void;
  onRemove: (imp: StatementImport) => void;
}

export function StatementListRow({
  imp,
  accounts,
  onSelect,
  onRetry,
  onRemove,
}: StatementActions & { imp: StatementImport; accounts: Account[] }) {
  const isReady = imp.status === 'ready';
  const hasFailed = imp.status === 'failed';
  const rowsAndDay = `${imp.rowCount} rows · uploaded ${longDate(imp.createdAt)}`;

  return (
    <div
      role="button"
      tabIndex={0}
      className={`${styles.importRow} ${imp.progress?.reconciled ? styles.importRowDone : ''}`}
      onClick={() => onSelect(imp.id)}
      onKeyDown={(e) => e.key === 'Enter' && onSelect(imp.id)}
    >
      <span className={`${parts.fileIcon} ${hasFailed ? parts.fileIconFailed : ''}`}>
        {hasFailed ? <WarningCircle size={20} /> : <FilePdf size={20} />}
      </span>
      {isReady && imp.summary?.length ? (
        <StatementIdentity identity={statementIdentity(imp.summary[0], accounts)} more={imp.summary.length - 1}>
          <span title={imp.fileName}>{imp.fileName}</span> · {rowsAndDay}
        </StatementIdentity>
      ) : (
        <div className={parts.fileText}>
          <strong title={imp.fileName}>{imp.fileName}</strong>
          {imp.status === 'processing' && (
            <>
              <span>{statementProgressLabel(imp)}</span>
              <ReadingProgress imp={imp} />
            </>
          )}
          {hasFailed && <span className={parts.failedText}>Couldn't be read</span>}
          {isReady && <span>{rowsAndDay}</span>}
        </div>
      )}
      {isReady &&
        imp.progress &&
        (imp.progress.reconciled ? (
          <span className={parts.reconciledChip} title="Every row matches and nothing is left over">
            <CheckCircle size={16} weight="fill" /> Reconciled
          </span>
        ) : (
          <span className={parts.todoChip}>{leftToDo(imp.progress)}</span>
        ))}
      {!imp.originalPrivate && (
        <div className={styles.rowActions}>
          {hasFailed && imp.jobId && (
            <IconButton
              label={`Retry reading ${imp.fileName}`}
              title="Retry reading"
              icon={<ArrowClockwise size={18} />}
              onClick={(e) => {
                e.stopPropagation();
                onRetry(imp);
              }}
            />
          )}
          <IconButton
            label={`Delete ${imp.fileName}`}
            title="Delete"
            icon={<Trash size={18} />}
            onClick={(e) => {
              e.stopPropagation();
              onRemove(imp);
            }}
          />
        </div>
      )}
      <CaretRight size={18} className={styles.chevron} />
    </div>
  );
}

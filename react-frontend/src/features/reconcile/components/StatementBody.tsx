import { ArrowClockwise, CircleNotch, Trash, WarningCircle } from '@phosphor-icons/react';
import { Button } from '@/components/common';
import type { Account } from '@/features/accounts/types/account.types';
import { errorText } from '@/utils';
import { progressPercent, statementProgressLabel, type useStatementReconciliation } from '../hooks/useStatements';
import type { StatementImport, StatementReconciliation } from '../types/reconcile.types';
import { ReadingProgress } from './ReadingProgress';
import { SectionReconcile } from './SectionReconcile';
import parts from './StatementParts.module.css';
import styles from './StatementBody.module.css';

function Reading({ imp }: { imp: StatementImport }) {
  const percent = progressPercent(imp);
  return (
    <div className={parts.stateCard}>
      <CircleNotch size={32} className={`${parts.spin} ${parts.stateIcon}`} />
      <h3>Reading your statement{percent !== null ? ` · ${percent}%` : ''}</h3>
      <ReadingProgress imp={imp} />
      <p>{statementProgressLabel(imp)}</p>
      <p className={parts.muted}>
        This can take a few minutes. You can leave this screen and come back; reading carries on.
      </p>
    </div>
  );
}

interface FailedProps {
  imp: StatementImport;
  onRetry: (imp: StatementImport) => void;
  onRemove: (imp: StatementImport) => void;
}

function Failed({ imp, onRetry, onRemove }: FailedProps) {
  return (
    <div className={parts.stateCard}>
      <WarningCircle size={32} className={`${parts.stateIcon} ${parts.stateIconFailed}`} />
      <h3>This statement couldn't be read</h3>
      {imp.error ? (
        <p className={styles.errorDetail} title={imp.error}>
          {errorText(imp.error)}
        </p>
      ) : (
        <p className={parts.muted}>
          {imp.originalPrivate
            ? 'The original is private.'
            : 'If the PDF is locked with a password, delete it and upload it again with the password.'}
        </p>
      )}
      {!imp.originalPrivate && (
        <div className={styles.stateActions}>
          {imp.jobId && (
            <Button variant="primary" onClick={() => onRetry(imp)}>
              <ArrowClockwise size={17} /> Try again
            </Button>
          )}
          <Button variant="secondary" onClick={() => onRemove(imp)}>
            <Trash size={17} /> Delete
          </Button>
        </div>
      )}
    </div>
  );
}

interface StatementBodyProps extends Omit<FailedProps, 'imp'> {
  detail: ReturnType<typeof useStatementReconciliation>;
  data: StatementReconciliation;
  accounts: Account[];
  onShowPage?: (page: number) => void;
  onShowLine?: (line: number) => void;
}

/** A statement's sections, or how far reading it has got. */
export function StatementBody({
  detail,
  data,
  accounts,
  onRetry,
  onRemove,
  onShowPage,
  onShowLine,
}: StatementBodyProps) {
  const { import: imp, sections } = data;
  if (imp.status === 'processing') return <Reading imp={imp} />;
  if (imp.status === 'failed') return <Failed imp={imp} onRetry={onRetry} onRemove={onRemove} />;

  const one = imp.droppedRows === 1;
  return (
    <div className={styles.sections}>
      {imp.droppedRows > 0 && (
        <p className={parts.warningBanner}>
          <WarningCircle size={18} />
          <span>
            {imp.droppedRows} row{one ? '' : 's'} had an unreadable date or amount and {one ? 'was' : 'were'} left out.
            Check the balance before trusting the totals.
          </span>
        </p>
      )}
      {sections.length === 0 && <p className={parts.muted}>No transactions were found in this statement.</p>}
      {sections.map((section) => (
        <SectionReconcile
          key={section.index}
          statementId={imp.id}
          section={section}
          accounts={accounts}
          showIdentity={sections.length > 1}
          onLink={detail.linkRow}
          onLinkMany={detail.link}
          onEditRow={detail.editRow}
          onRevertRow={detail.revertRow}
          onUnlink={detail.unlinkRow}
          onSetEMI={detail.setRowEMI}
          onSetAside={(transactionId, aside) => detail.setAside(section.index, transactionId, aside)}
          onAddDifference={detail.addDifference}
          onShowPage={onShowPage}
          onShowLine={onShowLine}
          onAccountChange={(accountId) => detail.setSectionAccount(section.index, accountId)}
          onCreate={detail.createMissing}
        />
      ))}
    </div>
  );
}

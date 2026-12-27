import { ArrowLeft, ArrowSquareOut, FileCsv, FilePdf, Trash } from '@phosphor-icons/react';
import { Button, IconButton } from '@/components/common';
import type { Account } from '@/features/accounts/types/account.types';
import { attempt, errorText } from '@/utils';
import type { Comparison } from '../hooks/useComparison';
import { openStatementPdf, type useStatementReconciliation } from '../hooks/useStatements';
import { longDate, statementIdentity } from '../statementIdentity';
import type { StatementImport, StatementSectionReconciliation } from '../types/reconcile.types';
import { StatementBody } from './StatementBody';
import { StatementCsvPanel } from './StatementCsvPanel';
import { StatementIdentity } from './StatementIdentity';
import { StatementPdfPanel } from './StatementPdfPanel';
import parts from './StatementParts.module.css';
import styles from './StatementView.module.css';

/** The CSV lines the reader took as transactions, in any tab. */
function rowLines(sections: StatementSectionReconciliation[] | undefined): Set<number> {
  const lines = new Set<number>();
  for (const s of sections ?? []) {
    const rows = [...s.missing, ...s.covered, ...s.matched.flatMap((m) => [m.row, ...(m.otherRows ?? [])])];
    for (const r of rows) if (r.line) lines.add(r.line);
  }
  return lines;
}

interface StatementViewProps {
  detail: ReturnType<typeof useStatementReconciliation>;
  /** The statement as the list has it, shown until the reconciliation loads. */
  listed?: StatementImport;
  /** Every account, closed ones too: a statement can be for one. */
  accounts: Account[];
  openAccounts: Account[];
  comparison: Comparison;
  onBack: () => void;
  onRetry: (imp: StatementImport) => void;
  onRemove: (imp: StatementImport) => void;
}

/** One statement: whose it is, its rows, and the original file beside them. */
export function StatementView({
  detail,
  listed,
  accounts,
  openAccounts,
  comparison,
  onBack,
  onRetry,
  onRemove,
}: StatementViewProps) {
  const current = detail.data?.import ?? listed;
  // a bank's CSV export shows as a table, with lines instead of pages
  const hasCsv = !!current?.hasFile && /\.csv$/i.test(current.fileName);
  const hasPdf = !!current?.hasFile && !hasCsv;
  const isComparing = comparison.isOpen && (hasPdf || hasCsv);
  const closeFile = () => comparison.setIsOpen(false);

  return (
    <>
      <button type="button" className={styles.back} onClick={onBack}>
        <ArrowLeft size={16} /> All statements
      </button>

      {current && (
        <header className={styles.detailHeader}>
          <StatementTitle
            imp={current}
            // the reconciliation's sections once loaded, else the list's summary
            sections={detail.data?.sections ?? current.summary ?? []}
            accounts={accounts}
          />
          <div className={styles.detailActions}>
            {(hasPdf || hasCsv) && (
              <Button
                variant="secondary"
                aria-pressed={comparison.isOpen}
                onClick={() => comparison.setIsOpen(!comparison.isOpen)}
              >
                {hasCsv ? <FileCsv size={17} /> : <FilePdf size={17} />}{' '}
                {comparison.isOpen ? 'Hide' : 'Compare with'} {hasCsv ? 'CSV' : 'PDF'}
              </Button>
            )}
            {hasPdf && !comparison.isOpen && (
              <IconButton
                label="Open the PDF in a new tab"
                title="Open the PDF in a new tab"
                icon={<ArrowSquareOut size={18} />}
                onClick={() => void attempt("Couldn't open the PDF", () => openStatementPdf(current.id))}
              />
            )}
            {!current.originalPrivate && (
              <IconButton
                label="Delete statement"
                title="Delete statement"
                icon={<Trash size={18} />}
                onClick={() => onRemove(current)}
              />
            )}
          </div>
        </header>
      )}

      <div className={isComparing ? styles.compareLayout : undefined}>
        {isComparing && hasPdf && (
          <StatementPdfPanel statementId={current.id} request={comparison.page} onClose={closeFile} />
        )}
        {isComparing && hasCsv && (
          <StatementCsvPanel
            statementId={current.id}
            request={comparison.line}
            rowLines={rowLines(detail.data?.sections)}
            onClose={closeFile}
          />
        )}
        <div className={styles.compareRows}>
          {detail.isLoading && !detail.data && <p className={parts.muted}>Loading…</p>}
          {detail.error && <p className={parts.error}>{errorText(detail.error)}</p>}
          {detail.data && (
            <StatementBody
              detail={detail}
              data={detail.data}
              accounts={openAccounts}
              onRetry={onRetry}
              onRemove={onRemove}
              onShowPage={hasPdf ? comparison.showPage : undefined}
              onShowLine={hasCsv ? comparison.showLine : undefined}
            />
          )}
        </div>
      </div>
    </>
  );
}

function StatementTitle({
  imp,
  sections,
  accounts,
}: {
  imp: StatementImport;
  sections: NonNullable<StatementImport['summary']>;
  accounts: Account[];
}) {
  return (
    <div className={styles.detailTitle}>
      {sections.length > 0 ? (
        <StatementIdentity size="lg" identity={statementIdentity(sections[0], accounts)} more={sections.length - 1}>
          <span title={imp.fileName}>{imp.fileName}</span> · uploaded {longDate(imp.createdAt)}
        </StatementIdentity>
      ) : (
        <>
          <h2 title={imp.fileName}>{imp.fileName}</h2>
          <p>Uploaded {longDate(imp.createdAt)}</p>
        </>
      )}
    </div>
  );
}

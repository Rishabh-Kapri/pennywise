import { SettingsTitle } from '@/features/settings/components/SettingsTitle';
import { FileMagnifyingGlass } from '@phosphor-icons/react';
import { useMemo } from 'react';
import { useSearchParams } from 'react-router-dom';
import { useAppSelector } from '@/app/hooks';
import { attempt } from '@/utils';
import { useComparison } from '../hooks/useComparison';
import { useStatementList, useStatementReconciliation } from '../hooks/useStatements';
import { useStatementUpload } from '../hooks/useStatementUpload';
import type { StatementImport } from '../types/reconcile.types';
import { StatementList } from './StatementList';
import { StatementView } from './StatementView';
import { UploadStatements } from './UploadStatements';
import styles from './StatementReconcile.module.css';

/** A statement read for this card, or uploaded from it and still being read. */
const isForCard = (imp: StatementImport, cardId: string) =>
  imp.accountIds?.length ? imp.accountIds.includes(cardId) : imp.defaultAccountId === cardId;

/**
 * Settings → Reconcile: upload bank/card statement PDFs and compare them with
 * the ledger. Two views: the list of statements (with upload), and one
 * statement (`&statement=<id>`). Matching is recomputed by the API on every
 * load, so rows created here turn into matches on the next fetch.
 *
 * A credit card's Statements tab (Accounts) renders this same component with
 * the card's accountId: uploads go to that card and only its statements show.
 */
export default function StatementReconcile({ accountId: cardId }: { accountId?: string } = {}) {
  const [searchParams, setSearchParams] = useSearchParams();
  const selectedId = searchParams.get('statement');
  const accounts = useAppSelector((state) => state.accounts.allAccounts);
  const openAccounts = useMemo(() => accounts.filter((acc) => !acc.closed && !acc.deleted && acc.id), [accounts]);

  const statements = useStatementList();
  const imports = useMemo(
    () => (cardId ? statements.imports.filter((imp) => isForCard(imp, cardId)) : statements.imports),
    [statements.imports, cardId],
  );
  const detail = useStatementReconciliation(selectedId);
  const comparison = useComparison();

  // pushed, not replaced, so the browser's Back returns to the list
  const select = (id: string | null) => {
    const next = new URLSearchParams(searchParams);
    if (id) next.set('statement', id);
    else next.delete('statement');
    setSearchParams(next);
    // each statement opens without its PDF
    comparison.reset();
  };

  const upload = useStatementUpload({
    initialAccountId: cardId ?? searchParams.get('account') ?? '',
    upload: statements.upload,
    onWatch: select,
  });

  const remove = async (imp: StatementImport) => {
    if (!window.confirm(`Delete ${imp.fileName}? Transactions already created stay in the ledger.`)) return;
    await attempt("Couldn't delete the statement", async () => {
      await statements.remove(imp.id);
      if (selectedId === imp.id) select(null);
    });
  };

  const retry = (imp: StatementImport) =>
    attempt("Couldn't retry", async () => {
      await statements.retry(imp.id);
      await detail.reload();
    }, 'Upload the statement again instead.');

  const changes = {
    onRetry: (imp: StatementImport) => void retry(imp),
    onRemove: (imp: StatementImport) => void remove(imp),
  };

  return (
    <div className={styles.page}>
      {selectedId ? (
        <StatementView
          detail={detail}
          listed={imports.find((imp) => imp.id === selectedId)}
          accounts={accounts}
          openAccounts={openAccounts}
          comparison={comparison}
          onBack={() => select(null)}
          {...changes}
        />
      ) : (
        <>
          {!cardId && (
            <header className={styles.header}>
              <SettingsTitle icon={FileMagnifyingGlass}>Reconcile statements</SettingsTitle>
              <p>
                Upload a bank or card statement. Pennywise reads it and shows which rows already match your transactions
                and which are missing.
              </p>
            </header>
          )}
          <UploadStatements upload={upload} accounts={openAccounts} asksAccount={!cardId} />
          <StatementList
            imports={imports}
            accounts={accounts}
            isLoading={statements.isLoading}
            error={statements.error}
            isOneCard={!!cardId}
            onSelect={select}
            {...changes}
          />
        </>
      )}
    </div>
  );
}

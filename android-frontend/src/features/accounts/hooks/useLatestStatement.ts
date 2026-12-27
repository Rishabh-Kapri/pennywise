import { useMemo } from 'react';
import { statementIsFor, useStatementList } from '../../reconcile/statementApi';
import type { StatementImport, StatementSectionSummary } from '../../reconcile/types';

export interface LatestStatement {
  section: StatementSectionSummary;
  statement: StatementImport;
}

/** How many statements were uploaded for a card, and the newest one read, by the period it covers. */
export function useLatestStatement(accountId: string) {
  const { imports } = useStatementList();
  const statements = useMemo(() => imports.filter((imp) => statementIsFor(imp, accountId)), [imports, accountId]);

  const latest = useMemo(() => {
    let best: LatestStatement | null = null;
    for (const imp of statements) {
      if (imp.status !== 'ready') continue;
      for (const section of imp.summary ?? []) {
        if (section.accountId && section.accountId !== accountId) continue;
        if (!best || (section.periodEnd ?? '') > (best.section.periodEnd ?? '')) best = { section, statement: imp };
      }
    }
    return best;
  }, [statements, accountId]);

  return { count: statements.length, latest };
}

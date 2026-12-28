import type { Account } from '@/features/accounts/types/account.types';
import type { StatementImport } from './types/reconcile.types';

export interface StatementGroup {
  /** The account's id, or 'none'. */
  key: string;
  hasAccount: boolean;
  name: string;
  list: StatementImport[];
}

/** The day a statement is for: its statement date, else its period's end, else the upload. */
function statementDay(imp: StatementImport): string {
  const s = imp.summary?.[0];
  return (s?.statementDate || s?.periodEnd || imp.createdAt).slice(0, 10);
}

/** The first account its sections are mapped to. */
const accountOf = (imp: StatementImport) => imp.accountIds?.[0] ?? imp.summary?.[0]?.accountId ?? '';

/**
 * Grouped by account, each group's newest statement first; the groups by
 * their newest statement too. Statements without an account come last.
 */
export function groupByAccount(imports: StatementImport[], accounts: Account[]): StatementGroup[] {
  const byAccount = new Map<string, StatementImport[]>();
  for (const imp of imports) {
    const id = accountOf(imp);
    byAccount.set(id, [...(byAccount.get(id) ?? []), imp]);
  }
  const groups = [...byAccount.entries()].map(([id, list]) => ({
    key: id || 'none',
    hasAccount: !!id,
    name: id
      ? (accounts.find((a) => a.id === id)?.name ?? list[0].summary?.[0]?.accountLabel ?? 'Account')
      : 'No account yet',
    list: [...list].sort((a, b) => statementDay(b).localeCompare(statementDay(a))),
  }));
  return groups.sort((a, b) => {
    if (a.hasAccount !== b.hasAccount) return a.hasAccount ? -1 : 1;
    return statementDay(b.list[0]).localeCompare(statementDay(a.list[0]));
  });
}

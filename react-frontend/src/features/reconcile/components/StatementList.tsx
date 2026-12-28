import { useEffect, useMemo, useState } from 'react';
import { CaretDown, CheckCircle } from '@phosphor-icons/react';
import { Button, Pill } from '@/components/common';
import type { Account } from '@/features/accounts/types/account.types';
import { errorText } from '@/utils';
import { groupByAccount, type StatementGroup } from '../statementGroups';
import type { StatementImport } from '../types/reconcile.types';
import { StatementListRow, type StatementActions } from './StatementListRow';
import parts from './StatementParts.module.css';
import styles from './StatementList.module.css';

const COLLAPSED_KEY = 'pennywise.reconcile.collapsedGroups';

/** The account groups the user folded away, kept between visits. */
function useCollapsedGroups() {
  const [collapsed, setCollapsed] = useState<string[]>(() => {
    try {
      const saved = JSON.parse(localStorage.getItem(COLLAPSED_KEY) ?? '[]');
      return Array.isArray(saved) ? saved.filter((k): k is string => typeof k === 'string') : [];
    } catch {
      return [];
    }
  });
  useEffect(() => {
    localStorage.setItem(COLLAPSED_KEY, JSON.stringify(collapsed));
  }, [collapsed]);
  const toggle = (key: string) => setCollapsed((c) => (c.includes(key) ? c.filter((k) => k !== key) : [...c, key]));
  return { collapsed, setCollapsed, toggle };
}

/** What's left to do in a folded group. */
function GroupStatus({ list }: { list: StatementImport[] }) {
  const open = list.filter((imp) => imp.status === 'ready' && imp.progress && !imp.progress.reconciled).length;
  if (open > 0) return <span className={parts.todoChip}>{open} to reconcile</span>;

  const busy = list.filter((imp) => imp.status !== 'ready').length;
  if (busy > 0) return <Pill>{busy} reading or failed</Pill>;

  return (
    <span className={parts.reconciledChip}>
      <CheckCircle size={14} weight="fill" /> All reconciled
    </span>
  );
}

interface StatementListProps extends StatementActions {
  imports: StatementImport[];
  accounts: Account[];
  isLoading: boolean;
  error: string | null;
  /** The list belongs to one card, so its statements need no headings. */
  isOneCard: boolean;
}

export function StatementList({ imports, accounts, isLoading, error, isOneCard, ...actions }: StatementListProps) {
  const { collapsed, setCollapsed, toggle } = useCollapsedGroups();
  const groups = useMemo(() => groupByAccount(imports, accounts), [imports, accounts]);
  const allCollapsed = groups.every((g) => collapsed.includes(g.key));
  // a card's own Statements tab has no header to fold it back
  const isTitled = (group: StatementGroup) => !isOneCard && (groups.length > 1 || group.hasAccount);

  return (
    <section className={styles.listSection} aria-label="Uploaded statements">
      {imports.length > 0 && <h3>{isOneCard ? "This card's statements" : 'Your statements'}</h3>}
      {isLoading && <p className={parts.muted}>Loading…</p>}
      {error && <p className={parts.error}>{errorText(error)}</p>}
      {!isOneCard && groups.length > 1 && (
        <div className={styles.groupTools}>
          <Button variant="link" onClick={() => setCollapsed(allCollapsed ? [] : groups.map((g) => g.key))}>
            {allCollapsed ? 'Expand all' : 'Collapse all'}
          </Button>
        </div>
      )}
      {groups.map((group) => {
        const { key, name, list } = group;
        const folded = isTitled(group) && collapsed.includes(key);
        return (
          <div key={key} className={styles.importGroup}>
            {isTitled(group) && (
              <h4 className={styles.importGroupTitle}>
                <button
                  type="button"
                  className={styles.groupToggle}
                  aria-expanded={!folded}
                  aria-controls={`statements-${key}`}
                  onClick={() => toggle(key)}
                >
                  <CaretDown size={16} weight="bold" className={folded ? styles.caretFolded : undefined} />
                  {name}
                  <span className={styles.groupCount}>
                    {list.length} statement{list.length === 1 ? '' : 's'}
                  </span>
                  {folded && <GroupStatus list={list} />}
                </button>
              </h4>
            )}
            {!folded && (
              <ul id={`statements-${key}`} className={styles.importList}>
                {list.map((imp) => (
                  <li key={imp.id}>
                    <StatementListRow imp={imp} accounts={accounts} {...actions} />
                  </li>
                ))}
              </ul>
            )}
          </div>
        );
      })}
    </section>
  );
}

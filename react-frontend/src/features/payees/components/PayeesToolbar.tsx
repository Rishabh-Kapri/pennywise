import { useEffect, useRef } from 'react';
import { ListChecks, MagnifyingGlass, Users, X } from '@phosphor-icons/react';
import type { PayeesView } from '../hooks/usePayeeRoute';
import styles from './PayeesToolbar.module.css';

const VIEWS = [
  { id: 'payees', label: 'Payees', Icon: Users },
  { id: 'rules', label: 'Rules', Icon: ListChecks },
] as const;

interface Props {
  view: PayeesView;
  onViewChange: (view: PayeesView) => void;
  search: string;
  onSearchChange: (search: string) => void;
}

/** Which view to show, and a search that "/" jumps to from anywhere on the page. */
export function PayeesToolbar({ view, onViewChange, search, onSearchChange }: Props) {
  const searchRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key !== '/' || event.metaKey || event.ctrlKey) return;
      const target = event.target as HTMLElement;
      if (target.closest('input, textarea, select, [contenteditable="true"]')) return;
      event.preventDefault();
      searchRef.current?.focus();
    };
    document.addEventListener('keydown', onKeyDown);
    return () => document.removeEventListener('keydown', onKeyDown);
  }, []);

  return (
    <div className={styles.toolbar}>
      <div className={styles.tabs} role="tablist" aria-label="Payees view">
        {VIEWS.map(({ id, label, Icon }) => (
          <button
            key={id}
            type="button"
            role="tab"
            aria-selected={view === id}
            className={view === id ? styles.tabActive : ''}
            onClick={() => onViewChange(id)}>
            <Icon size={16} /> {label}
          </button>
        ))}
      </div>
      <label className={styles.search}>
        <MagnifyingGlass size={16} />
        <input
          ref={searchRef}
          value={search}
          placeholder={view === 'rules' ? 'Search bank strings, payees, categories' : 'Search payees and their bank strings'}
          onChange={(event) => onSearchChange(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === 'Escape') {
              onSearchChange('');
              event.currentTarget.blur();
            }
          }}
        />
        {search ? (
          <button type="button" className={styles.searchClear} aria-label="Clear search" onClick={() => onSearchChange('')}>
            <X size={14} />
          </button>
        ) : (
          <kbd>/</kbd>
        )}
      </label>
    </div>
  );
}

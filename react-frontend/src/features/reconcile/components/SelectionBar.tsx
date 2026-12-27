import type { ReactNode } from 'react';
import { CircleNotch, LinkSimple, Plus } from '@phosphor-icons/react';
import { Button } from '@/components/common';
import { CategoryDropdown } from '@/features/category/components/CategoryDropdown';
import { PayeeDropdown } from '@/features/payees/components/PayeeDropdown';
import type { MissingRows } from '../hooks/useMissingRows';
import parts from './StatementParts.module.css';
import styles from './SelectionBar.module.css';

/** What the ticked rows of a tab can do, pinned under the list. */
export function PinnedBar({ className = '', children }: { className?: string; children: ReactNode }) {
  return (
    <>
      <div className={`${styles.bar} ${className}`}>{children}</div>
      {/* room under the bar, so it never sits on the last row */}
      <div className={styles.barSpacer} aria-hidden />
    </>
  );
}

interface SelectionBarProps {
  missing: MissingRows;
  rowCount: number;
  onToggleLinking: () => void;
  /** The list of transactions to link the ticked rows to, while it's open. */
  linkPanel: ReactNode;
}

/** The ticked missing rows: how many, a payee, category and note for all of them, and adding or linking them. */
export function SelectionBar({ missing, rowCount, onToggleLinking, linkPanel }: SelectionBarProps) {
  const { selected, updateSelected, creating } = missing;

  return (
    <PinnedBar className={styles.selectionBar}>
      <div className={styles.barCount}>
        <strong>{selected.length}</strong>
        <span>of {rowCount} selected</span>
        <Button variant="link" onClick={() => updateSelected({ selected: false })}>
          Clear
        </Button>
      </div>
      <div className={styles.bulkFields}>
        <div>
          <PayeeDropdown
            variant="form"
            value=""
            placeholder="Payee for all"
            onClick={(_, name) => updateSelected({ payeeName: name })}
            onCreate={(name) => updateSelected({ payeeName: name })}
          />
        </div>
        <div>
          <CategoryDropdown
            variant="form"
            value=""
            placeholder="Category for all"
            onClick={(id) => updateSelected({ categoryId: id })}
          />
        </div>
        <input
          className={parts.cellInput}
          placeholder="Note for all"
          aria-label="Note for every selected row"
          onKeyDown={(e) => {
            if (e.key === 'Enter') updateSelected({ note: e.currentTarget.value });
          }}
          onBlur={(e) => e.currentTarget.value && updateSelected({ note: e.currentTarget.value })}
        />
      </div>
      <div className={styles.barActions}>
        <Button
          variant="secondary"
          title="They're one payment in Pennywise: link them to it"
          onClick={onToggleLinking}
        >
          <LinkSimple size={17} /> Link to one
        </Button>
        <Button variant="primary" disabled={creating} onClick={() => void missing.createSelected()}>
          {creating ? <CircleNotch size={18} className={parts.spin} /> : <Plus size={18} />}
          {selected.length > 1 ? `Add ${selected.length} transactions` : 'Add transaction'}
        </Button>
      </div>
      {linkPanel && <div className={styles.barPanel}>{linkPanel}</div>}
    </PinnedBar>
  );
}

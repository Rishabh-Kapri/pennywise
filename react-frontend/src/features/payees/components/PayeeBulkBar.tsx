import { GitMerge, Trash, X } from '@phosphor-icons/react';
import { Button, IconButton } from '@/components/common';
import styles from './PayeeBulkBar.module.css';

interface Props {
  count: number;
  onMerge: () => void;
  onDelete: () => void;
  onClear: () => void;
}

/** What can be done to the ticked payees, floating over the bottom of the list. */
export function PayeeBulkBar({ count, onMerge, onDelete, onClear }: Props) {
  return (
    <div className={styles.bar} role="toolbar" aria-label="Selected payees">
      <span>
        <strong>{count}</strong> selected
      </span>
      <div className={styles.actions}>
        <Button
          variant="ghost"
          size="sm"
          disabled={count < 2}
          title={count < 2 ? 'Select at least two payees to merge' : undefined}
          onClick={onMerge}>
          <GitMerge size={15} /> Merge
        </Button>
        <Button variant="dangerGhost" size="sm" onClick={onDelete}>
          <Trash size={15} /> Delete
        </Button>
        <IconButton
          label="Clear selection"
          size="sm"
          icon={<X size={15} />}
          onClick={onClear}
        />
      </div>
    </div>
  );
}

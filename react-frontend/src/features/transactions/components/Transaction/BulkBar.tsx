import { Button } from '@/components/common';
import type { BulkSelection } from '../../hooks/useBulkSelection';
import styles from './BulkBar.module.css';

export function BulkBar({ selection }: { selection: BulkSelection }) {
  const { ids, approvableIds, approving, deleting } = selection;
  const busy = approving || deleting;
  if (ids.length === 0) return null;

  return (
    <div className={styles.bar} role="toolbar" aria-label="Selected transactions">
      <span className={styles.count}>{ids.length} selected</span>
      <Button variant="secondary" size="sm" disabled={busy} onClick={selection.clear}>
        Clear
      </Button>
      <Button
        variant="primary"
        size="sm"
        disabled={busy || approvableIds.length === 0}
        title={approvableIds.length === 0 ? 'None of the selected transactions need approval' : undefined}
        onClick={() => void selection.approveAll()}>
        {approving ? 'Approving…' : `Approve${approvableIds.length > 0 ? ` (${approvableIds.length})` : ''}`}
      </Button>
      <Button variant="danger" size="sm" disabled={busy} onClick={() => void selection.deleteAll()}>
        {deleting ? 'Deleting…' : 'Delete'}
      </Button>
    </div>
  );
}

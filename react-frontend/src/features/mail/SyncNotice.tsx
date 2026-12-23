import { useNavigate } from 'react-router-dom';
import { Button } from '@/components/common';
import { getLocaleDate } from '@/utils/date.utils';
import styles from '../owed/Owed.module.css';
import { useSyncStatus } from './useSyncStatus';

/** Beside numbers built from imports: says when some may be missing. */
export function SyncNotice() {
  const status = useSyncStatus();
  const navigate = useNavigate();
  if (!status || (!status.incompleteSince && !status.failed)) return null;
  return (
    <div role="status" className={`${styles.section} ${styles.card}`}>
      {status.incompleteSince && (
        <div className={styles.row}>
          <span>
            Email sync stopped on {getLocaleDate(status.incompleteSince, { day: 'numeric', month: 'short' }, ['en-IN'])}. Transactions since then
            may be missing.
          </span>
          {status.mailboxes.length > 0 && (
            <Button size="sm" variant="ghost" onClick={() => navigate('/settings?section=mail')}>
              Check email sync
            </Button>
          )}
        </div>
      )}
      {status.failed > 0 && (
        <div className={styles.row}>
          <span>
            {status.failed} {status.failed === 1 ? 'import' : 'imports'} failed in the last 30 days.
          </span>
          <Button size="sm" variant="ghost" onClick={() => navigate('/settings?section=jobs')}>
            See what failed
          </Button>
        </div>
      )}
    </div>
  );
}

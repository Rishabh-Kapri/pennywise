import { useEffect, useState } from 'react';
import { apiClient } from '@/utils';
import type { Bill } from '../../bill';
import styles from './BillPicture.module.css';

/** The bill's own file, once it has loaded. */
export function BillPicture({ bill }: { bill: Bill }) {
  const [url, setUrl] = useState<string | null>(null);
  useEffect(() => {
    let made: string | undefined;
    let gone = false;
    apiClient
      .fetchBlobUrl(`receipts/${bill.id}/file`)
      .then((next) => {
        if (gone) {
          URL.revokeObjectURL(next);
          return;
        }
        made = next;
        setUrl(next);
      })
      .catch(() => undefined);
    return () => {
      gone = true;
      if (made) URL.revokeObjectURL(made);
    };
  }, [bill.id]);
  if (!url) return <div className={styles.picture} />;
  return (
    <div className={styles.picture}>
      {bill.mimeType === 'application/pdf' ? <iframe src={url} title="The bill" /> : <img src={url} alt="The bill" />}
    </div>
  );
}

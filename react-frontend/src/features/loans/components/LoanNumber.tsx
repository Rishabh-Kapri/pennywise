import { useState } from 'react';
import { Button } from '@/components/common';
import styles from './LoanOverview.module.css';

/** Hidden until asked for, so it doesn't show in a screenshot or over a shoulder. */
export function LoanNumber({ number }: { number: string }) {
  const [shown, setShown] = useState(false);
  return (
    <p className={styles.number}>
      Loan account {shown ? number : `•••• ${number.slice(-4)}`}
      <Button variant="link" size="sm" onClick={() => setShown(!shown)}>
        {shown ? 'Hide' : 'Show'}
      </Button>
    </p>
  );
}

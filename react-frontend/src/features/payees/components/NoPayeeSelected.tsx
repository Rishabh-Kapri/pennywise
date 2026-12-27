import { Users } from '@phosphor-icons/react';
import { Button } from '@/components/common';
import styles from './NoPayeeSelected.module.css';

/** What the detail side says until a payee is picked. */
export function NoPayeeSelected({ duplicates, onReview }: { duplicates: number; onReview: () => void }) {
  return (
    <div className={styles.empty}>
      <Users size={28} />
      <h3>Pick a payee</h3>
      <p>See how much goes to them, which category they usually land in, and the rules that match them.</p>
      {duplicates > 0 && (
        <Button variant="secondary" onClick={onReview}>
          Review {duplicates} possible {duplicates === 1 ? 'duplicate' : 'duplicates'}
        </Button>
      )}
      <p className={styles.kbdHint}>
        <kbd>/</kbd> search · <kbd>↑</kbd>
        <kbd>↓</kbd> move through the list
      </p>
    </div>
  );
}

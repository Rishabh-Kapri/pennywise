import { useAppSelector } from '@/app/hooks';
import { describeParts, isSplit, type CategoryPart } from '../../split';
import type { Transaction } from '../../types/transaction.types';
import styles from '../Transaction/Transaction.module.css';

function SplitName({ name, parts }: { name: string; parts: CategoryPart[] }) {
  const categories = useAppSelector((state) => state.categories.allCategories);
  return (
    <span className={styles.categoryPill} title={describeParts(parts, (id) => categories.find((c) => c.id === id)?.name)}>
      <span className={styles.splitName}>{name}</span>
      <span className={styles.splitMore}>&nbsp;+ {parts.length - 1} more</span>
    </span>
  );
}

/** A row's category; a split payment names its largest part and lists the rest on hover. */
export function CategoryName({ txn }: { txn: Transaction }) {
  if (!txn.categoryName) return <span className={styles.note}>–</span>;
  if (isSplit(txn.categoryParts)) return <SplitName name={txn.categoryName} parts={txn.categoryParts} />;
  return <span className={styles.categoryPill}>{txn.categoryName}</span>;
}

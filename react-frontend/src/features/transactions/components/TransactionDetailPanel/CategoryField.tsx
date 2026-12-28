import { useAppSelector } from '@/app/hooks';
import { Button } from '@/components/common';
import { CategoryDropdown } from '@/features/category/components/CategoryDropdown';
import { isSplit, startSplit } from '../../split';
import type { Transaction } from '../../types/transaction.types';
import { SplitEditor } from './SplitEditor';
import { useSplit } from './useSplit';
import styles from './CategoryField.module.css';

interface Props {
  txn: Transaction;
  variant: 'form' | 'inline';
  onChange: (changes: Partial<Transaction>) => void;
}

/** A transaction's category, or the several a split payment has. */
export function CategoryField({ txn, variant, onChange }: Props) {
  const inflowId = useAppSelector((state) => state.budgets.selectedBudget?.metadata?.inflowCategoryId);
  const { total, canSplit, change } = useSplit(txn, onChange);

  if (isSplit(txn.categoryParts)) return <SplitEditor total={total} parts={txn.categoryParts} onChange={change} />;

  return (
    <div className={`${styles.single} ${variant === 'form' ? styles.singleForm : ''}`}>
      <CategoryDropdown
        value={txn.categoryName ?? ''}
        onClick={(id, name) => onChange({ categoryId: id || null, categoryName: name || null })}
        variant={variant}
      />
      {canSplit && (
        <Button
          variant="ghost"
          size="sm"
          title="Divide this over several categories"
          onClick={() => change(startSplit(total, txn.categoryId === inflowId ? '' : (txn.categoryId ?? '')))}>
          Split
        </Button>
      )}
    </div>
  );
}

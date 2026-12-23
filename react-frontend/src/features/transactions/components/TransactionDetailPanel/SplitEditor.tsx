import { useLayoutEffect, useRef, useState } from 'react';
import { PlusIcon, XIcon } from '@phosphor-icons/react';
import { useAppSelector } from '@/app/hooks';
import { Button, Input } from '@/components/common';
import { BudgetAccountNames } from '@/features/accounts/types/account.types';
import { CategoryDropdown } from '@/features/category/components/CategoryDropdown';
import { evaluateAmount } from '@/utils/expression';
import {
  isSplit,
  mainCategory,
  removePart,
  setPartAmount,
  splitProblem,
  startSplit,
  unassigned,
  type CategoryPart,
} from '../../split';
import type { Transaction } from '../../types/transaction.types';
import { transactionNet } from '../../utils/amount';
import styles from './SplitEditor.module.css';

const budgetAccounts = new Set<string>(BudgetAccountNames.map(({ value }) => value));

/** One part's amount. Keeps what was typed, so "12." and sums like 450+120 survive while typing. */
function PartAmount({ label, amount, onChange }: { label: string; amount: number; onChange: (amount: number) => void }) {
  const [draft, setDraft] = useState<string | null>(null);
  const input = useRef<HTMLInputElement | null>(null);
  const editing = draft !== null;
  // once the raw number has replaced the grouped one, before any typing
  useLayoutEffect(() => {
    if (editing) input.current?.select();
  }, [editing]);
  const shown = amount ? amount.toLocaleString('en-IN', { maximumFractionDigits: 2 }) : '';
  return (
    <span className={styles.amount}>
      <span aria-hidden="true">₹</span>
      <Input
        ref={input}
        inputMode="decimal"
        aria-label={label}
        placeholder="0"
        value={draft ?? shown}
        invalid={Boolean(draft) && evaluateAmount(draft ?? '') === null}
        onFocus={() => setDraft(amount ? String(amount) : '')}
        onBlur={() => setDraft(null)}
        onChange={(e) => {
          setDraft(e.target.value);
          const value = e.target.value.trim() ? evaluateAmount(e.target.value) : 0;
          if (value !== null) onChange(Math.max(0, value));
        }}
      />
    </span>
  );
}

function SplitEditor({ total, parts, onChange }: { total: number; parts: CategoryPart[]; onChange: (parts: CategoryPart[]) => void }) {
  const categories = useAppSelector((state) => state.categories.allCategories);
  const nameOf = (id: string) => categories.find((c) => c.id === id)?.name ?? '';
  const problem = splitProblem(total, parts);
  return (
    <div className={styles.split} role="group" aria-label="Split over categories">
      <ul className={styles.parts}>
        {parts.map((part, index) => (
          <li key={index} className={styles.part}>
            <CategoryDropdown
              variant="form"
              required
              placeholder="Choose a category"
              value={nameOf(part.categoryId)}
              exclude={parts.filter((_, i) => i !== index).map((other) => other.categoryId)}
              onClick={(categoryId) => onChange(parts.map((p, i) => (i === index ? { ...p, categoryId } : p)))}
            />
            <PartAmount
              label={`Amount for ${nameOf(part.categoryId) || `part ${index + 1}`}`}
              amount={Math.abs(part.amount)}
              onChange={(amount) => onChange(setPartAmount(total, parts, index, amount))}
            />
            <Button
              variant="ghost"
              size="sm"
              iconOnly
              aria-label={`Remove ${nameOf(part.categoryId) || `part ${index + 1}`}`}
              onClick={() => onChange(removePart(total, parts, index))}
            >
              <XIcon size={15} />
            </Button>
          </li>
        ))}
      </ul>
      {problem && (
        <p className={unassigned(total, parts) ? styles.off : styles.hint} role="status">
          {problem}
        </p>
      )}
      <div className={styles.actions}>
        <Button variant="ghost" size="sm" onClick={() => onChange([...parts, { categoryId: '', amount: Math.max(0, unassigned(total, parts)) }])}>
          <PlusIcon size={13} weight="bold" />
          Add category
        </Button>
        <Button variant="ghost" size="sm" onClick={() => onChange([])}>
          Remove split
        </Button>
      </div>
    </div>
  );
}

/** A transaction's category, or the several a split payment has. */
export function CategoryField({
  txn,
  variant,
  onChange,
  onCategory,
}: {
  txn: Transaction;
  variant: 'form' | 'inline';
  onChange: (key: 'categoryParts', parts: CategoryPart[]) => void;
  onCategory: (id: string, name: string) => void;
}) {
  const categories = useAppSelector((state) => state.categories.allCategories);
  const inflowId = useAppSelector((state) => state.budgets.selectedBudget?.metadata?.inflowCategoryId);
  const account = useAppSelector((state) => state.accounts.allAccounts.find((a) => a.id === txn.accountId));
  const payee = useAppSelector((state) => state.payees.allPayees.find((p) => p.id === txn.payeeId));
  const total = transactionNet(txn);

  // The payment is filed under its largest part; with one row left that row is its category.
  const change = (parts: CategoryPart[]) => {
    const id = mainCategory(parts.length ? parts : (txn.categoryParts ?? []).filter((part) => part.categoryId));
    onChange('categoryParts', isSplit(parts) ? parts : []);
    onCategory(id, categories.find((c) => c.id === id)?.name ?? '');
  };

  if (isSplit(txn.categoryParts)) return <SplitEditor total={total} parts={txn.categoryParts} onChange={change} />;

  const canSplit =
    total !== 0 &&
    !txn.transferAccountId &&
    !payee?.transferAccountId &&
    (!account || budgetAccounts.has(account.type));
  return (
    <div className={`${styles.single} ${variant === 'form' ? styles.singleForm : ''}`}>
      <CategoryDropdown value={txn.categoryName ?? ''} onClick={onCategory} variant={variant} />
      {canSplit && (
        <Button
          variant="ghost"
          size="sm"
          title="Divide this over several categories"
          onClick={() => change(startSplit(total, txn.categoryId === inflowId ? '' : (txn.categoryId ?? '')))}
        >
          Split
        </Button>
      )}
    </div>
  );
}

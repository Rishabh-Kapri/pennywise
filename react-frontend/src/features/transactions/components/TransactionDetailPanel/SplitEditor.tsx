import { useLayoutEffect, useRef, useState } from 'react';
import { PlusIcon, XIcon } from '@phosphor-icons/react';
import { useAppSelector } from '@/app/hooks';
import { Button, Input } from '@/components/common';
import { CategoryDropdown } from '@/features/category/components/CategoryDropdown';
import { evaluateAmount } from '@/utils/expression';
import {
  removePart,
  setPartAmount,
  splitProblem,
  unassigned,
  type CategoryPart,
} from '../../split';
import styles from './SplitEditor.module.css';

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

interface Props {
  total: number;
  parts: CategoryPart[];
  onChange: (parts: CategoryPart[]) => void;
}

export function SplitEditor({ total, parts, onChange }: Props) {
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

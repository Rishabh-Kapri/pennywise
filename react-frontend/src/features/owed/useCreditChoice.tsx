import { useState, type ReactNode } from 'react';
import { useAppSelector } from '@/app/hooks';
import { Field, Select } from '@/components/common';
import { describeParts } from '../transactions/split';
import { offersCategory, type ExpectedPayment, type ExpectedPayments, type ExpectedTransaction } from './useExpectedPayments';
import styles from './Owed.module.css';

/** Where a credit's money goes once it's matched: the question to show, if there is one, and the match itself. */
export function useCreditChoice(e: ExpectedPayment, credit: ExpectedTransaction | null | undefined, h: ExpectedPayments) {
  // Kept with the credit it's about, so the next one starts fresh.
  const [chosen, setChosen] = useState<{ credit?: string; useCategory?: boolean; part?: string }>({});
  const { useCategory = e.kind === 'refund', part = '' } = chosen.credit === credit?.id ? chosen : {};
  const categories = useAppSelector((state) => state.categories.allCategories);
  const nameOf = (id: string) => categories.find((c) => c.id === id)?.name;
  const offer = credit ? offersCategory(e, credit) : null;
  const parts = e.transaction?.categoryParts ?? [];
  const into = !offer
    ? undefined
    : offer === 'ask'
      ? nameOf(part)
      : offer === 'split'
        ? 'the purchase’s categories'
        : (nameOf(offer.categoryId) ?? e.transaction?.categoryName);

  let question: ReactNode = null;
  if (offer === 'ask') {
    question = (
      <Field label="Put it back in">
        {(id) => (
          <Select id={id} value={part} onChange={(x) => setChosen({ credit: credit?.id, part: x.target.value })}>
            <option value="">Keep its own category</option>
            {parts.map((p) => (
              <option key={p.categoryId} value={p.categoryId}>
                {nameOf(p.categoryId) ?? 'Category'}
              </option>
            ))}
          </Select>
        )}
      </Field>
    );
  } else if (offer) {
    question = (
      <label className={styles.check}>
        <input type="checkbox" checked={useCategory} onChange={(x) => setChosen({ credit: credit?.id, useCategory: x.target.checked })} />
        {offer === 'split' ? `Split it like the purchase: ${describeParts(parts, nameOf)}` : `Put it back in ${into}`}
      </label>
    );
  }
  const match = async () => {
    if (!credit) return false;
    return offer === 'ask'
      ? h.match(e, credit, { useCategory: Boolean(part), part, into })
      : h.match(e, credit, { useCategory: Boolean(offer) && useCategory, into });
  };
  return { question, match };
}

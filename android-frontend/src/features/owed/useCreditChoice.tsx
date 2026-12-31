import { useState, type ReactNode } from 'react';
import { useAppSelector } from '../../app/hooks';
import { Caption } from '../../components/AppText';
import { ChoiceChips, SwitchRow } from '../../components/Form';
import { describeParts } from '../transactions/split';
import { offersCategory, type ExpectedPayment, type ExpectedPayments, type ExpectedTransaction } from './useExpectedPayments';

/** Where a credit's money goes once it's matched: the question to show, if there is one, and the match itself. */
export function useCreditChoice(e: ExpectedPayment, credit: ExpectedTransaction | null | undefined, h: ExpectedPayments) {
  // Kept with the credit it's about, so the next one starts fresh.
  const [chosen, setChosen] = useState<{ credit?: string; useCategory?: boolean; part?: string }>({});
  const { useCategory = e.kind === 'refund', part = '' } = chosen.credit === credit?.id ? chosen : {};
  const groups = useAppSelector((state) => state.categories.allCategoryGroups);
  const nameOf = (id: string) => groups.flatMap((g) => g.categories).find((c) => c.id === id)?.name;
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
      <>
        <Caption>Put it back in</Caption>
        <ChoiceChips
          options={[
            { value: '', label: 'Keep its own category' },
            ...parts.map((p) => ({ value: p.categoryId, label: nameOf(p.categoryId) ?? 'Category' }))
          ]}
          value={part}
          onChange={(value) => setChosen({ credit: credit?.id, part: value })}
        />
      </>
    );
  } else if (offer) {
    question = (
      <SwitchRow
        title={offer === 'split' ? `Split it like the purchase: ${describeParts(parts, nameOf)}` : `Put it back in ${into}`}
        value={useCategory}
        onChange={(value) => setChosen({ credit: credit?.id, useCategory: value })}
      />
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

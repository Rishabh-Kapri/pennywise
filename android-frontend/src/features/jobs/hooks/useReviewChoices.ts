import { useMemo } from 'react';
import { useAppSelector } from '../../../app/hooks';
import type { PickerOption } from '../../../components/Picker';
import { choosableAccounts } from '../reviewForm';

/** The payees, categories and accounts a reviewed message can go in. */
export function useReviewChoices() {
  const allAccounts = useAppSelector((state) => state.accounts.allAccounts);
  const payees = useAppSelector((state) => state.payees.allPayees);
  const groups = useAppSelector((state) => state.categories.allCategoryGroups);

  return useMemo(() => {
    const accounts = choosableAccounts(allAccounts);
    const visible = [...groups.filter((group) => group.isSystem), ...groups.filter((group) => !group.isSystem)]
      .filter((group) => group.name !== 'Hidden')
      .map((group) => ({ ...group, categories: group.categories.filter((c) => c.id && !c.hidden && !c.deleted) }));
    // Review sends the payee's name, so names are the ids here.
    const names = [...new Set(payees.filter((p) => !p.deleted && !p.transferAccountId).map((p) => p.name))];

    return {
      accounts,
      categories: visible.flatMap((group) => group.categories),
      payeeOptions: names.sort((a, b) => a.localeCompare(b)).map((name): PickerOption => ({ id: name, label: name })),
      categoryOptions: visible.flatMap((group) =>
        group.categories.map(
          (category): PickerOption => ({
            id: category.id as string,
            label: category.name,
            group: group.isSystem ? 'Inflow' : group.name
          })
        )
      ),
      accountOptions: accounts.map(
        (account): PickerOption => ({
          id: account.id as string,
          label: account.name,
          sublabel: account.suffix ? `··${account.suffix}` : undefined
        })
      )
    };
  }, [allAccounts, payees, groups]);
}

export type ReviewChoices = ReturnType<typeof useReviewChoices>;

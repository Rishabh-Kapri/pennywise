import { useMemo } from 'react';
import { useAppSelector } from '../../../app/hooks';
import type { PickerOption } from '../../../components/Picker';
import { usePickerOptions } from '../usePickerOptions';

export type ListKey = 'accountIds' | 'payeeIds' | 'categoryIds' | 'tagIds';

/** Names for filter ids, from the store; closed accounts and hidden categories included. */
export function useFilterNames() {
  const accounts = useAppSelector((state) => state.accounts.allAccounts);
  const payees = useAppSelector((state) => state.payees.allPayees);
  const groups = useAppSelector((state) => state.categories.allCategoryGroups);
  const tags = useAppSelector((state) => state.tags.tags);

  return useMemo(() => {
    const index = (list: { id?: string; name: string }[]) =>
      new Map(list.filter((item) => item.id).map((item) => [item.id as string, item.name]));
    return {
      accountIds: index(accounts),
      payeeIds: index(payees),
      categoryIds: index(groups.flatMap((group) => group.categories)),
      tagIds: index(tags),
      tagColors: new Map(tags.filter((tag) => tag.id).map((tag) => [tag.id as string, tag.color]))
    };
  }, [accounts, payees, groups, tags]);
}

interface FilterList {
  key: ListKey;
  label: string;
  placeholder: string;
  options: PickerOption[];
}

/** The filters that take any number of values, each with what it can pick from. */
export function useFilterLists(): FilterList[] {
  const { allPayeeOptions, categoryOptions } = usePickerOptions();
  const accounts = useAppSelector((state) => state.accounts.allAccounts);
  const tags = useAppSelector((state) => state.tags.tags);

  // closed accounts too: their history is still worth finding
  const accountOptions: PickerOption[] = useMemo(
    () =>
      accounts
        .filter((account) => account.id && !account.deleted)
        .map((account) => ({
          id: account.id as string,
          label: account.name,
          sublabel: account.suffix ? `••${account.suffix}` : undefined,
          group: account.closed ? 'Closed' : 'Open'
        }))
        .sort((a, b) => (a.group === b.group ? 0 : a.group === 'Open' ? -1 : 1)),
    [accounts]
  );
  const tagOptions: PickerOption[] = useMemo(
    () => tags.filter((tag) => tag.id).map((tag) => ({ id: tag.id as string, label: tag.name, color: tag.color })),
    [tags]
  );

  return [
    { key: 'accountIds', label: 'Accounts', placeholder: 'Any account', options: accountOptions },
    { key: 'payeeIds', label: 'Payees', placeholder: 'Any payee', options: allPayeeOptions },
    { key: 'categoryIds', label: 'Categories', placeholder: 'Any category', options: categoryOptions },
    { key: 'tagIds', label: 'Tags', placeholder: 'Any tag', options: tagOptions }
  ];
}

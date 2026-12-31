import { useMemo } from 'react';
import { useAppSelector } from '../../app/hooks';
import type { PickerOption } from '../../components/Picker';
import { formatCurrency } from '../../utils/date';
import { payablePayees } from '../payees/payeeUtils';
import type { Payee } from '../payees/types';

function toPayeeOptions(payees: Payee[]): PickerOption[] {
  const live = payees.filter((payee) => payee.id && !payee.deleted);
  const byName = (a: { name: string }, b: { name: string }) => a.name.localeCompare(b.name);
  return [
    ...live
      .filter((payee) => !payee.transferAccountId)
      .sort(byName)
      .map((payee) => ({ id: payee.id as string, label: payee.name, group: 'Payees' })),
    ...live
      .filter((payee) => payee.transferAccountId)
      .sort(byName)
      .map((payee) => ({ id: payee.id as string, label: payee.name, group: 'Transfers' }))
  ];
}

/**
 * Account, payee and category choices in the order the transaction editor
 * lists them: open accounts; payees then transfers; Inflow then the budget's
 * groups, like the web picker. With a month, each category also says what is
 * available in it. `payeeOptions` are for choosing; `allPayeeOptions` also have
 * transfers to closed accounts, for filtering and naming past payments.
 */
export function usePickerOptions(month?: string) {
  const accounts = useAppSelector((state) => state.accounts.allAccounts);
  const payees = useAppSelector((state) => state.payees.allPayees);
  const groups = useAppSelector((state) => state.categories.allCategoryGroups);

  const accountOptions: PickerOption[] = useMemo(
    () =>
      accounts
        .filter((account) => account.id && !account.closed && !account.deleted)
        .map((account) => ({
          id: account.id as string,
          label: account.name,
          sublabel: formatCurrency(account.balance ?? 0)
        })),
    [accounts]
  );

  const allPayeeOptions = useMemo(() => toPayeeOptions(payees), [payees]);
  const payeeOptions = useMemo(() => toPayeeOptions(payablePayees(payees, accounts)), [payees, accounts]);

  const categoryOptions: PickerOption[] = useMemo(() => {
    const ordered = [...groups.filter((group) => group.isSystem), ...groups.filter((group) => !group.isSystem)];
    return ordered
      .filter((group) => group.name !== 'Hidden')
      .flatMap((group) =>
        group.categories
          .filter((category) => category.id && !category.hidden && !category.deleted)
          .map((category) => {
            const available = month ? category.balance?.[month] : undefined;
            return {
              id: category.id as string,
              label: category.name,
              sublabel: group.isSystem || available === undefined ? undefined : `${formatCurrency(available)} available`,
              group: group.isSystem ? 'Inflow' : group.name
            };
          })
      );
  }, [groups, month]);

  return { accountOptions, payeeOptions, allPayeeOptions, categoryOptions };
}

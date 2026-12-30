import { useMemo } from 'react';
import { useAppSelector } from '@/app/hooks';
import type { DropdownProps } from '@/components/common/pickers/types';
import { MultiSelectMenu } from '@/components/common/pickers/MultiSelectMenu';
import { SearchSelect } from '@/components/common/pickers/SearchSelect';
import { payablePayees } from '@/features/payees/payeeUtils';

export function PayeeDropdown({
  value,
  onClick,
  autoFocus,
  variant = 'inline',
  multiple = false,
  selectedIds = [],
  onChangeMultiple,
  placeholder,
  counts,
  onCreate,
}: DropdownProps) {
  const { allPayees } = useAppSelector((state) => state.payees);
  const { allAccounts } = useAppSelector((state) => state.accounts);

  // choosing several is a filter over history, which includes closed accounts
  const payeeItems = useMemo(
    () =>
      (multiple ? allPayees : payablePayees(allPayees, allAccounts))
        .filter((payee) => payee.id)
        .map((payee) => ({ id: payee.id!, name: payee.name })),
    [allPayees, allAccounts, multiple],
  );

  if (multiple) {
    return (
      <MultiSelectMenu
        id="payee-filter-menu"
        items={payeeItems}
        selectedIds={selectedIds}
        onChange={(ids) =>
          onChangeMultiple?.(ids, payeeItems.filter((item) => ids.includes(item.id)).map((item) => item.name))
        }
        placeholder={placeholder || 'Select payee'}
        noun="payees"
        counts={counts}
        variant={variant}
      />
    );
  }

  return (
    <SearchSelect
      value={value}
      items={payeeItems}
      onSelect={(item) => onClick(item.id, item.name)}
      placeholder={placeholder || 'Select payee'}
      emptyText="No payees found"
      onCreate={onCreate}
      autoFocus={autoFocus}
      variant={variant}
      menuWidth={variant === 'ghost' ? 260 : undefined}
    />
  );
}

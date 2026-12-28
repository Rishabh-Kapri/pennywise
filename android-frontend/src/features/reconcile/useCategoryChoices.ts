import { useMemo } from 'react';
import { useAppSelector } from '../../app/hooks';
import type { PickerOption } from '../../components/Picker';

/** The categories a row can go in, inflow first, and their names by id. */
export function useCategoryChoices() {
  const groups = useAppSelector((state) => state.categories.allCategoryGroups);
  const categoryOptions: PickerOption[] = useMemo(() => {
    const ordered = [...groups.filter((g) => g.isSystem), ...groups.filter((g) => !g.isSystem)];
    return ordered
      .filter((group) => group.name !== 'Hidden')
      .flatMap((group) =>
        group.categories
          .filter((c) => c.id && !c.hidden && !c.deleted)
          .map((c) => ({ id: c.id as string, label: c.name, group: group.isSystem ? 'Inflow' : group.name }))
      );
  }, [groups]);
  const categoryName = useMemo(
    () => Object.fromEntries(categoryOptions.map((o) => [o.id, o.label])) as Record<string, string>,
    [categoryOptions]
  );

  return { categoryOptions, categoryName };
}

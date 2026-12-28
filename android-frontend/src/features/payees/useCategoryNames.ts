import { useMemo } from 'react';
import { useAppSelector } from '../../app/hooks';
import type { PickerOption } from '../../components/Picker';

export function useCategoryNames() {
  const groups = useAppSelector((state) => state.categories.allCategoryGroups);
  return useMemo(() => {
    const names: Record<string, string> = {};
    const options: PickerOption[] = [];
    const ordered = [...groups.filter((group) => group.isSystem), ...groups.filter((group) => !group.isSystem)];
    for (const group of ordered) {
      for (const category of group.categories) {
        if (!category.id) continue;
        names[category.id] = category.name;
        if (!category.hidden && group.name !== 'Hidden') {
          options.push({ id: category.id, label: category.name, group: group.isSystem ? 'Inflow' : group.name });
        }
      }
    }
    return { names, options };
  }, [groups]);
}

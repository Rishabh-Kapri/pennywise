import type { CategoryGroup } from '@/features/category/types/category.types';

export function monthTotals(groups: CategoryGroup[], month: string) {
  return groups.reduce(
    (sum, group) => ({
      assigned: sum.assigned + (group.budgeted?.[month] ?? 0),
      activity: sum.activity + (group.activity?.[month] ?? 0),
      available: sum.available + (group.balance?.[month] ?? 0),
    }),
    { assigned: 0, activity: 0, available: 0 },
  );
}

import type { Tag } from '@/features/tags/types/tag.types';
import type { DatedTag } from '@/features/tags/utils';

/** Tags with names that differ only in this are the same. */
export const normalizeTagName = (name: string) => name.trim().toLowerCase();

interface TagEntry {
  tag: Tag;
  dated: DatedTag | null;
}

interface TagGroup {
  key: string;
  label: string | null;
  entries: TagEntry[];
}

/** Dated tags by year (newest first, then by month); the rest in "Other", A–Z. */
export function groupTags(entries: TagEntry[]): TagGroup[] {
  const byYear = new Map<number, TagEntry[]>();
  const other: TagEntry[] = [];
  for (const entry of entries) {
    if (entry.dated) {
      const list = byYear.get(entry.dated.year) ?? [];
      list.push(entry);
      byYear.set(entry.dated.year, list);
    } else {
      other.push(entry);
    }
  }
  const byName = (a: TagEntry, b: TagEntry) =>
    a.tag.name.localeCompare(b.tag.name, undefined, { sensitivity: 'base' });
  other.sort(byName);

  // No dated tags: one plain list, no headings.
  if (byYear.size === 0) return [{ key: 'all', label: null, entries: other }];

  const groups: TagGroup[] = [...byYear.entries()]
    .sort(([a], [b]) => b - a)
    .map(([year, list]) => ({
      key: String(year),
      label: String(year),
      entries: list.sort((a, b) => b.dated!.month - a.dated!.month || byName(a, b)),
    }));
  if (other.length) groups.push({ key: 'other', label: 'Other', entries: other });
  return groups;
}

import { useState } from 'react';
import type { StatementCreateItem, StatementRow } from './types';

export interface RowDraft {
  selected: boolean;
  payeeName: string;
  categoryId: string;
}

export type MissingDrafts = ReturnType<typeof useMissingDrafts>;

/** What the user has ticked and typed on the rows missing from Pennywise. */
export function useMissingDrafts(rows: StatementRow[]) {
  const [drafts, setDrafts] = useState<Record<string, RowDraft>>({});

  const draftFor = (row: StatementRow): RowDraft =>
    drafts[row.id] ?? {
      selected: false,
      payeeName: row.payee,
      categoryId: row.suggestedCategoryId ?? ''
    };

  const update = (row: StatementRow, patch: Partial<RowDraft>) =>
    setDrafts((prev) => ({
      ...prev,
      [row.id]: { ...draftFor(row), ...patch }
    }));

  const selected: StatementCreateItem[] = rows
    .filter((row) => draftFor(row).selected)
    .map((row) => {
      const draft = draftFor(row);
      return {
        rowId: row.id,
        payeeName: draft.payeeName.trim() || undefined,
        categoryId: draft.categoryId || undefined
      };
    });

  return { draftFor, update, selected, clear: () => setDrafts({}) };
}

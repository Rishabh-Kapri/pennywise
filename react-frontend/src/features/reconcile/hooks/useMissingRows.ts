import { useCallback, useMemo, useState } from 'react';
import { useAttempt } from '@/hooks/useAttempt';
import { errorText, toast } from '@/utils';
import type { StatementCreateItem, StatementCreateResult, StatementRow } from '../types/reconcile.types';

/** What the user chose for a missing row, before it's added. */
export interface RowDraft {
  selected: boolean;
  payeeName: string;
  categoryId: string;
  note: string;
}

function sayCreated({ created, skipped, failed }: StatementCreateResult) {
  const parts: string[] = [];
  if (skipped.length) parts.push(`${skipped.length} already there`);
  if (failed.length) parts.push(`${failed.length} failed: ${errorText(failed[0].error)}`);
  const title = `Created ${created.length} transaction${created.length === 1 ? '' : 's'}`;
  const description = parts.join(' · ') || 'They are unapproved, so you can review them in Transactions.';
  if (failed.length) toast.warning(title, { description });
  else toast.success(title, { description });
}

/** The missing rows' drafts: what's ticked and typed, and adding the ticked ones. */
export function useMissingRows(
  rows: StatementRow[],
  onCreate: (items: StatementCreateItem[]) => Promise<StatementCreateResult>,
) {
  const [drafts, setDrafts] = useState<Record<string, RowDraft>>({});
  const [creating, attemptCreate] = useAttempt();

  // What a row starts with before it's touched: the payee an earlier statement's same
  // line was given, and a suggested category. Kept, so memoised rows see the same object.
  const defaults = useMemo<Record<string, RowDraft>>(
    () =>
      Object.fromEntries(
        rows.map((row) => [
          row.id,
          {
            selected: false,
            payeeName: row.suggestedPayeeName || row.payee,
            categoryId: row.suggestedCategoryId ?? '',
            note: '',
          },
        ]),
      ),
    [rows],
  );
  const draftOf = (rowId: string) => drafts[rowId] ?? defaults[rowId];

  const update = useCallback(
    (rowId: string, patch: Partial<RowDraft>) =>
      setDrafts((prev) => ({ ...prev, [rowId]: { ...(prev[rowId] ?? defaults[rowId]), ...patch } })),
    [defaults],
  );

  const updateAll = (changed: StatementRow[], patch: Partial<RowDraft>) =>
    setDrafts((prev) => ({
      ...prev,
      ...Object.fromEntries(changed.map((row) => [row.id, { ...draftOf(row.id), ...patch }])),
    }));

  const selected = rows.filter((row) => draftOf(row.id).selected);
  const allSelected = rows.length > 0 && selected.length === rows.length;

  const createSelected = async () => {
    if (!selected.length) return;
    await attemptCreate("Couldn't create the transactions", async () => {
      const items = selected.map((row) => {
        const draft = draftOf(row.id);
        return {
          rowId: row.id,
          payeeName: draft.payeeName.trim() || undefined,
          categoryId: draft.categoryId || undefined,
          note: draft.note.trim() || undefined,
        };
      });
      sayCreated(await onCreate(items));
      setDrafts({});
    });
  };

  return {
    draftOf,
    update,
    selected,
    allSelected,
    toggleAll: () => updateAll(rows, { selected: !allSelected }),
    updateSelected: (patch: Partial<RowDraft>) => updateAll(selected, patch),
    creating,
    createSelected,
  };
}

export type MissingRows = ReturnType<typeof useMissingRows>;

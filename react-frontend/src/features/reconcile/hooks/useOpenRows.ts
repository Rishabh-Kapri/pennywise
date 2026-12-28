import { useMemo, useState, type Dispatch, type SetStateAction } from 'react';

/** Open one row's panel, or close it when it's the one already open; null closes any. */
const toggler = (set: Dispatch<SetStateAction<string | null>>) => (id: string | null) =>
  set((current) => (id === null || current === id ? null : id));

/** The row whose link list, editor or note is open: one of each at most, in any tab. */
export function useOpenRows() {
  const [linking, setLinking] = useState<string | null>(null);
  const [editing, setEditing] = useState<string | null>(null);
  const [noting, setNoting] = useState<string | null>(null);

  // stable, so memoised rows skip re-rendering
  const toggles = useMemo(
    () => ({ toggleLink: toggler(setLinking), toggleEdit: toggler(setEditing), toggleNote: toggler(setNoting) }),
    [],
  );
  return { linking, editing, noting, ...toggles };
}

export type OpenRows = ReturnType<typeof useOpenRows>;

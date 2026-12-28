import { useState } from 'react';
import { Check, PencilSimpleLine, X } from '@phosphor-icons/react';
import { IconButton } from '@/components/common';
import styles from './PayeeName.module.css';

interface Props {
  name: string;
  canRename: boolean;
  saving: boolean;
  /** Resolves false when it failed. */
  onRename: (name: string) => Promise<boolean>;
}

/** A payee's name, edited in place. */
export function PayeeName({ name, canRename, saving, onRename }: Props) {
  const [isRenaming, setIsRenaming] = useState(false);
  const [draft, setDraft] = useState(name);

  const cancel = () => {
    setIsRenaming(false);
    setDraft(name);
  };

  const submit = async () => {
    const next = draft.trim();
    if (!next || next === name) {
      cancel();
      return;
    }
    if (await onRename(next)) setIsRenaming(false);
  };

  if (isRenaming) {
    return (
      <form
        className={styles.renameForm}
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}>
        <input
          className={styles.renameInput}
          value={draft}
          autoFocus
          aria-label="Payee name"
          onChange={(event) => setDraft(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === 'Escape') {
              event.stopPropagation();
              cancel();
            }
          }}
        />
        <IconButton label="Save name" size="sm" type="submit" disabled={saving} icon={<Check size={16} />} />
        <IconButton label="Cancel rename" size="sm" icon={<X size={16} />} onClick={cancel} />
      </form>
    );
  }

  return (
    <h2>
      {name}
      {canRename && (
        <button
          type="button"
          className={styles.inlineEdit}
          aria-label="Rename payee"
          onClick={() => setIsRenaming(true)}>
          <PencilSimpleLine size={16} />
        </button>
      )}
    </h2>
  );
}

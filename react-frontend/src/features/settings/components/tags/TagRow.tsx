import { useState } from 'react';
import { CheckIcon, PencilSimpleIcon, TrashIcon, XIcon } from '@phosphor-icons/react';
import { useAppDispatch } from '@/app/hooks';
import { Button, IconButton } from '@/components/common';
import { deleteTag, updateTag } from '@/features/tags/store/tagSlice';
import type { Tag } from '@/features/tags/types/tag.types';
import { type DatedTag, tagColor } from '@/features/tags/utils';
import { attempt, errorMessage, toast } from '@/utils';
import { TagColorPicker } from './TagColorPicker';
import { normalizeTagName } from './tagGroups';
import styles from './TagRow.module.css';

/** One tag: recoloured, renamed or deleted in place. */
export function TagRow({
  tag,
  dated,
  nameTaken,
}: {
  tag: Tag;
  dated: DatedTag | null;
  nameTaken: (name: string, exceptId: string) => boolean;
}) {
  const dispatch = useAppDispatch();
  const [isEditing, setIsEditing] = useState(false);
  const [isConfirmingDelete, setIsConfirmingDelete] = useState(false);
  const [name, setName] = useState(tag.name);

  const save = (patch: Partial<Tag>) =>
    attempt('Could not update tag', async () => {
      await dispatch(updateTag({ id: tag.id, tag: { ...tag, ...patch } })).unwrap();
    }, 'Please try again.');

  const trimmed = name.trim();
  const duplicate = trimmed !== '' && normalizeTagName(trimmed) !== normalizeTagName(tag.name) && nameTaken(trimmed, tag.id);

  const commitRename = async () => {
    if (!trimmed || duplicate) return;
    setIsEditing(false);
    if (trimmed !== tag.name) await save({ name: trimmed });
  };

  const cancelRename = () => {
    setName(tag.name);
    setIsEditing(false);
  };

  const remove = async () => {
    try {
      await dispatch(deleteTag(tag.id)).unwrap();
      toast.success('Tag deleted', { description: `“${tag.name}” was removed.` });
    } catch (err) {
      toast.error('Could not delete tag', { description: errorMessage(err, 'Please try again.') });
      setIsConfirmingDelete(false);
    }
  };

  return (
    <li className={`${styles.row} ${isEditing ? styles.rowEditing : ''}`}>
      {dated && <span className={styles.month}>{dated.monthLabel}</span>}
      <TagColorPicker
        id={`tag-color-${tag.id}`}
        color={tagColor(tag)}
        onSelect={(color) => color !== tag.color && save({ color })}
        label={`Change colour of ${tag.name}`}
      />

      {isEditing ? (
        <div className={styles.renameWrap}>
          <input
            className={`${styles.renameInput} ${duplicate ? styles.inputInvalid : ''}`}
            value={name}
            autoFocus
            onFocus={(e) => e.target.select()}
            onChange={(e) => setName(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') commitRename();
              if (e.key === 'Escape') cancelRename();
            }}
            aria-label="Tag name"
            aria-invalid={duplicate}
          />
          {duplicate && <span className={styles.hint}>Name already in use</span>}
        </div>
      ) : (
        <button
          type="button"
          className={styles.name}
          onClick={() => {
            setName(tag.name);
            setIsEditing(true);
            setIsConfirmingDelete(false);
          }}
          title={dated ? `${tag.name} · click to rename` : 'Rename'}>
          {dated ? dated.place || tag.name : tag.name}
        </button>
      )}

      <div className={`${styles.actions} ${isEditing || isConfirmingDelete ? styles.actionsVisible : ''}`}>
        {/* The first button is a Button in all three states, so it keeps focus when they change. */}
        {isEditing ? (
          <>
            <Button
              variant="ghost"
              iconOnly
              onClick={commitRename}
              disabled={!trimmed || duplicate}
              aria-label="Save name">
              <CheckIcon size={18} />
            </Button>
            <IconButton label="Cancel rename" icon={<XIcon size={18} />} onClick={cancelRename} />
          </>
        ) : isConfirmingDelete ? (
          <>
            <Button variant="danger" onClick={remove}>
              Delete
            </Button>
            <IconButton label="Keep tag" icon={<XIcon size={18} />} onClick={() => setIsConfirmingDelete(false)} />
          </>
        ) : (
          <>
            <Button
              variant="ghost"
              iconOnly
              onClick={() => {
                setName(tag.name);
                setIsEditing(true);
              }}
              aria-label={`Rename ${tag.name}`}
              title="Rename">
              <PencilSimpleIcon size={18} />
            </Button>
            <IconButton
              label={`Delete ${tag.name}`}
              variant="dangerGhost"
              title="Delete"
              icon={<TrashIcon size={18} />}
              onClick={() => setIsConfirmingDelete(true)}
            />
          </>
        )}
      </div>
    </li>
  );
}

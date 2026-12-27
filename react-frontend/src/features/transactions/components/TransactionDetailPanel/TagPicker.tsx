import { useRef, useState, type KeyboardEvent } from 'react';
import { CheckIcon, PlusIcon } from '@phosphor-icons/react';
import { useAppDispatch } from '@/app/hooks';
import { Button } from '@/components/common';
import { Popover } from '@/components/common/Popover/Popover';
import { createTag } from '@/features/tags/store/tagSlice';
import type { Tag } from '@/features/tags/types/tag.types';
import { getAutoColor, tagColor, tagLabel, tagMatches } from '@/features/tags/utils';
import { useAttempt } from '@/hooks/useAttempt';
import parts from './PanelParts.module.css';
import styles from './TagPicker.module.css';

/** The button that opens the tag menu, which can also make a new tag from what is searched. */
export function TagPicker({
  allTags,
  selectedTagIds,
  onChange,
}: {
  allTags: Tag[];
  selectedTagIds: string[];
  onChange: (tagIds: string[]) => void;
}) {
  const dispatch = useAppDispatch();
  const [isOpen, setIsOpen] = useState(false);
  const [query, setQuery] = useState('');
  const [isCreating, attempt] = useAttempt();
  const triggerRef = useRef<HTMLButtonElement | null>(null);

  const name = query.trim();
  const needle = name.toLowerCase();
  const shownTags = allTags.filter((tag) => tagMatches(tag.name, needle));
  const exactMatch = allTags.find((tag) => tag.name.trim().toLowerCase() === needle);

  const toggleTag = (tagId: string) =>
    onChange(selectedTagIds.includes(tagId) ? selectedTagIds.filter((id) => id !== tagId) : [...selectedTagIds, tagId]);

  const closePicker = () => {
    setIsOpen(false);
    setQuery('');
  };

  const createAndAdd = async () => {
    if (!name || isCreating) return;
    await attempt("Couldn't create that tag", async () => {
      const tag = await dispatch(createTag({ name, color: getAutoColor(name) })).unwrap();
      onChange([...selectedTagIds, tag.id]);
      setQuery('');
    }, 'Please try again.');
  };

  const handleSearchKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key !== 'Enter' || !name) return;
    event.preventDefault();
    if (exactMatch) {
      toggleTag(exactMatch.id);
      setQuery('');
    } else {
      void createAndAdd();
    }
  };

  return (
    <>
      <Button
        variant="ghost"
        size="sm"
        className={styles.editButton}
        ref={triggerRef}
        aria-pressed={isOpen}
        onClick={() => (isOpen ? closePicker() : setIsOpen(true))}
        aria-expanded={isOpen}>
        <PlusIcon size={13} weight="bold" />
        {selectedTagIds.length > 0 ? 'Edit' : 'Add'}
      </Button>
      <Popover id="transaction-detail-tags" isOpen={isOpen} triggerRef={triggerRef} width={240} onClose={closePicker}>
        <div className={styles.search}>
          <input
            className={styles.input}
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            onKeyDown={handleSearchKeyDown}
            placeholder="Search or create tags"
            aria-label="Search or create tags"
            autoFocus
          />
        </div>
        <div className={styles.menu}>
          {allTags.length === 0 && !name && <div className={parts.emptyValue}>No tags yet</div>}
          {name && !exactMatch && (
            <button
              type="button"
              className={styles.item}
              disabled={isCreating}
              onClick={() => void createAndAdd()}>
              <PlusIcon size={13} weight="bold" className={styles.check} />
              <span className={styles.name}>Create "{name}"</span>
            </button>
          )}
          {shownTags.map((tag) => (
            <button
              key={tag.id}
              type="button"
              className={styles.item}
              onClick={() => toggleTag(tag.id)}
              aria-pressed={selectedTagIds.includes(tag.id)}>
              <span className={parts.tagDot} style={{ backgroundColor: tagColor(tag) }} aria-hidden="true" />
              <span className={styles.name} title={tag.name}>{tagLabel(tag.name)}</span>
              {selectedTagIds.includes(tag.id) && <CheckIcon size={14} weight="bold" className={styles.check} />}
            </button>
          ))}
        </div>
      </Popover>
    </>
  );
}

import { SettingsEmpty } from '@/features/settings/components/SettingsEmpty';
import { useMemo, useState } from 'react';
import { MagnifyingGlassIcon, PlusIcon, TagIcon, XIcon } from '@phosphor-icons/react';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { Button, Pill } from '@/components/common';
import { createTag, selectAllTags } from '@/features/tags/store/tagSlice';
import { getAutoColor, parseDatedTag, tagMatches } from '@/features/tags/utils';
import { useAttempt } from '@/hooks/useAttempt';
import { TagColorPicker } from './tags/TagColorPicker';
import { TagFormatInfo } from './tags/TagFormatInfo';
import { groupTags, normalizeTagName } from './tags/tagGroups';
import { TagRow } from './tags/TagRow';
import { SettingsTitle } from './SettingsTitle';
import styles from './TagSettings.module.css';

export function TagSettings() {
  const dispatch = useAppDispatch();
  const allTags = useAppSelector(selectAllTags);
  const [query, setQuery] = useState('');
  const [pickedColor, setPickedColor] = useState<string | null>(null);
  const [isCreating, attemptCreate] = useAttempt();

  const trimmed = query.trim();
  const exactMatch = allTags.some((tag) => normalizeTagName(tag.name) === normalizeTagName(trimmed));
  const canCreate = trimmed !== '' && !exactMatch && !isCreating;
  const newColor = pickedColor ?? getAutoColor(trimmed || 'tag');

  const groups = useMemo(() => {
    const q = normalizeTagName(query);
    const entries = allTags
      .map((tag) => ({ tag, dated: parseDatedTag(tag.name) }))
      .filter(({ tag }) => tagMatches(tag.name, q));
    return entries.length ? groupTags(entries) : [];
  }, [allTags, query]);

  const nameTaken = (name: string, exceptId: string) =>
    allTags.some((tag) => tag.id !== exceptId && normalizeTagName(tag.name) === normalizeTagName(name));

  const handleCreate = async () => {
    if (!canCreate) return;
    await attemptCreate('Could not create tag', async () => {
      await dispatch(createTag({ name: trimmed, color: newColor })).unwrap();
      setQuery('');
      setPickedColor(null);
    }, 'Please try again.');
  };

  return (
    <div>
      <div className={styles.header}>
        <div>
          <div className={styles.titleRow}>
            <SettingsTitle icon={TagIcon}>Tags</SettingsTitle>
            <TagFormatInfo />
          </div>
          <p className={styles.subtitle}>Label transactions across categories. Click a name to rename it.</p>
        </div>
        {allTags.length > 0 && (
          <Pill>
            {allTags.length} {allTags.length === 1 ? 'tag' : 'tags'}
          </Pill>
        )}
      </div>

      <div className={styles.toolbar}>
        <div className={styles.searchBox}>
          {canCreate ? (
            <TagColorPicker id="tag-color-new" color={newColor} onSelect={setPickedColor} label="New tag colour" />
          ) : (
            <MagnifyingGlassIcon size={18} className={styles.searchIcon} />
          )}
          <input
            className={styles.searchInput}
            placeholder={allTags.length ? 'Search or add a tag' : 'Add your first tag'}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') handleCreate();
              if (e.key === 'Escape') setQuery('');
            }}
            aria-label="Search or add a tag"
          />
          {query && (
            <button type="button" className={styles.clearBtn} onClick={() => setQuery('')} aria-label="Clear">
              <XIcon size={16} />
            </button>
          )}
        </div>
        <Button variant="primary" size="lg" onClick={handleCreate} disabled={!canCreate}>
          <PlusIcon size={17} weight="bold" />
          <span>Add</span>
        </Button>
      </div>

      {allTags.length === 0 ? (
        <SettingsEmpty icon={TagIcon} title="No tags yet">
          Add one above, or type a new tag straight onto a transaction.
        </SettingsEmpty>
      ) : groups.length === 0 ? (
        <SettingsEmpty icon={MagnifyingGlassIcon} title={`No tag matches “${trimmed}”.`}>
          Press <kbd className={styles.kbd}>Enter</kbd> to add it.
        </SettingsEmpty>
      ) : (
        <div className={styles.list}>
          {groups.map((group) => (
            <section key={group.key} className={styles.group}>
              {group.label && (
                <h3 className={styles.groupHeader}>
                  <span>{group.label}</span>
                  <span className={styles.groupCount}>{group.entries.length}</span>
                </h3>
              )}
              <ul className={styles.groupList}>
                {group.entries.map(({ tag, dated }) => (
                  <TagRow key={tag.id} tag={tag} dated={dated} nameTaken={nameTaken} />
                ))}
              </ul>
            </section>
          ))}
        </div>
      )}
    </div>
  );
}

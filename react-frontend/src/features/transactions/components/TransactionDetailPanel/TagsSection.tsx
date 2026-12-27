import { useAppSelector } from '@/app/hooks';
import { tagColor, tagLabel } from '@/features/tags/utils';
import type { Transaction } from '../../types/transaction.types';
import { TagPicker } from './TagPicker';
import parts from './PanelParts.module.css';
import styles from './TagsSection.module.css';

interface Props {
  txn: Transaction;
  onChange: (changes: Partial<Transaction>) => void;
}

export function TagsSection({ txn, onChange }: Props) {
  const allTags = useAppSelector((state) => state.tags.allTags);
  const tagIds = txn.tagIds ?? [];
  const tags = allTags.filter((tag) => tagIds.includes(tag.id));

  return (
    <section className={parts.section}>
      <div className={parts.sectionHeader}>
        <span className={parts.sectionTitle}>Tags</span>
        <TagPicker allTags={allTags} selectedTagIds={tagIds} onChange={(next) => onChange({ tagIds: next })} />
      </div>
      {tags.length === 0 ? (
        <span className={parts.emptyValue}>No tags</span>
      ) : (
        <div className={styles.list}>
          {tags.map((tag) => (
            <span key={tag.id} className={styles.badge} title={tag.name}>
              <span className={parts.tagDot} style={{ backgroundColor: tagColor(tag) }} aria-hidden="true" />
              {tagLabel(tag.name)}
            </span>
          ))}
        </div>
      )}
    </section>
  );
}

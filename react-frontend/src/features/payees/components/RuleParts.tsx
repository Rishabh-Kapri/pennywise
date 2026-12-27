import { PencilSimpleLine, Trash, Warning } from '@phosphor-icons/react';
import { IconButton } from '@/components/common';
import type { PayeeRule } from '../types/payee.types';
import styles from './RuleParts.module.css';

/** How a rule matches, and the bank string it looks for. */
export function RuleMatch({ rule }: { rule: PayeeRule }) {
  return (
    <>
      <span className={rule.matchType === 'PATTERN' ? styles.typePattern : styles.typeExact}>
        {rule.matchType === 'PATTERN' ? 'Pattern' : 'Exact'}
      </span>
      <code className={styles.matchString} title={rule.matchString}>
        {rule.matchString}
      </code>
    </>
  );
}

export function RuleCategory({ rule, categoryNameById }: { rule: PayeeRule; categoryNameById: Record<string, string> }) {
  return rule.categoryId ? (
    <span className={styles.categoryChip}>{rule.categoryName ?? categoryNameById[rule.categoryId]}</span>
  ) : (
    <span className={styles.categoryMissing}>
      <Warning size={13} /> No category
    </span>
  );
}

export function RuleActions({ onEdit, onDelete }: { onEdit: () => void; onDelete: () => void }) {
  return (
    <>
      <IconButton label="Edit rule" size="sm" icon={<PencilSimpleLine size={15} />} onClick={onEdit} />
      <IconButton
        label="Delete rule"
        variant="dangerGhost"
        size="sm"
        icon={<Trash size={15} />}
        onClick={onDelete}
      />
    </>
  );
}

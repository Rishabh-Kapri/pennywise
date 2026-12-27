import { ArrowRight } from '@phosphor-icons/react';
import { Button } from '@/components/common';
import { getLocaleDate } from '@/utils/date.utils';
import type { PayeeRule } from '../types/payee.types';
import { RuleActions, RuleCategory, RuleMatch } from './RuleParts';
import rules from './RuleParts.module.css';
import styles from './RulesTable.module.css';

interface Props {
  rule: PayeeRule;
  categoryNameById: Record<string, string>;
  /** How it did on the tested bank string, when it matched. */
  tested?: 'winner' | 'matched';
  onOpenPayee: () => void;
  onEdit: () => void;
  onDelete: () => void;
}

export function RuleRow({ rule, categoryNameById, tested, onOpenPayee, onEdit, onDelete }: Props) {
  return (
    <div
      role="row"
      className={`${styles.row} ${tested === 'winner' ? styles.winner : tested === 'matched' ? styles.matched : ''}`}>
      <span role="cell" className={styles.match}>
        <RuleMatch rule={rule} />
      </span>
      <span role="cell" className={styles.payee}>
        <ArrowRight size={13} className={rules.arrow} />
        <Button variant="link" onClick={onOpenPayee}>
          {rule.payeeName ?? 'Unknown payee'}
        </Button>
      </span>
      <span role="cell">
        <RuleCategory rule={rule} categoryNameById={categoryNameById} />
      </span>
      <span role="cell" className={styles.date}>
        {rule.createdAt ? getLocaleDate(rule.createdAt, { day: 'numeric', month: 'short', year: 'numeric' }) : '—'}
      </span>
      <span role="cell" className={rules.actions}>
        <RuleActions onEdit={onEdit} onDelete={onDelete} />
      </span>
    </div>
  );
}

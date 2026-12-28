import { useMemo, useState } from 'react';
import { ArrowRight, MagnifyingGlass, Plus, Warning } from '@phosphor-icons/react';
import { Button } from '@/components/common';
import type { PayeeRuleInput } from '../store/payeeSlice';
import type { Payee, PayeeRule } from '../types/payee.types';
import { RuleEditor } from './RuleEditor';
import { RuleActions, RuleCategory, RuleMatch } from './RuleParts';
import parts from './PayeeParts.module.css';
import ruleParts from './RuleParts.module.css';
import styles from './PayeeRules.module.css';

interface Props {
  payeeId?: string;
  rules: PayeeRule[];
  allRules: PayeeRule[];
  payees: Payee[];
  categoryNameById: Record<string, string>;
  saving: boolean;
  onSaveRule: (input: PayeeRuleInput) => Promise<boolean>;
  onDeleteRule: (rule: PayeeRule) => void;
}

/** One payee's rules: add, edit, filter and delete them. */
export function PayeeRules({
  payeeId,
  rules,
  allRules,
  payees,
  categoryNameById,
  saving,
  onSaveRule,
  onDeleteRule,
}: Props) {
  // 'new' for the add form, a rule id while editing that rule
  const [editing, setEditing] = useState<string | null>(null);
  const [ruleQuery, setRuleQuery] = useState('');
  const inactiveRules = rules.filter((rule) => !rule.categoryId).length;

  const visibleRules = useMemo(() => {
    const query = ruleQuery.trim().toLowerCase();
    if (!query) return rules;
    return rules.filter(
      (rule) => rule.matchString.toLowerCase().includes(query) || rule.categoryName?.toLowerCase().includes(query),
    );
  }, [rules, ruleQuery]);

  const editorProps = {
    payeeId,
    payees,
    allRules,
    categoryNameById,
    saving,
    onSave: async (input: PayeeRuleInput) => {
      if (await onSaveRule(input)) setEditing(null);
    },
    onCancel: () => setEditing(null),
  };

  return (
    <section className={styles.section}>
      <div className={styles.header}>
        <div className={parts.blurb}>
          <h3>
            Rules <span className={styles.count}>{rules.length}</span>
          </h3>
          <p>When a bank email’s merchant or UPI handle matches, the transaction gets this payee and category.</p>
        </div>
        {editing !== 'new' && (
          <Button variant="primary" onClick={() => setEditing('new')}>
            <Plus size={15} weight="bold" /> Add rule
          </Button>
        )}
      </div>

      {inactiveRules > 0 && (
        <div className={styles.notice}>
          <Warning size={15} />
          {inactiveRules === 1 ? '1 rule has' : `${inactiveRules} rules have`} no category, so the email pipeline
          skips {inactiveRules === 1 ? 'it' : 'them'}.
        </div>
      )}

      {editing === 'new' && <RuleEditor {...editorProps} />}

      {rules.length > 5 && (
        <label className={styles.search}>
          <MagnifyingGlass size={14} />
          <input
            value={ruleQuery}
            placeholder={`Filter ${rules.length} rules`}
            onChange={(event) => setRuleQuery(event.target.value)}
          />
        </label>
      )}

      <div className={styles.cards}>
        {visibleRules.map((rule) =>
          editing === rule.id ? (
            <RuleEditor key={rule.id} {...editorProps} rule={rule} allowPayeeChange />
          ) : (
            <div key={rule.id} className={styles.card}>
              <RuleMatch rule={rule} />
              <ArrowRight size={14} className={ruleParts.arrow} />
              <RuleCategory rule={rule} categoryNameById={categoryNameById} />
              <div className={ruleParts.actions}>
                <RuleActions onEdit={() => setEditing(rule.id)} onDelete={() => onDeleteRule(rule)} />
              </div>
            </div>
          ),
        )}
        {rules.length === 0 && editing !== 'new' && (
          <div className={styles.empty}>
            <p>No rules yet.</p>
            <span>
              Add the merchant name or UPI handle from this payee’s bank emails, and future emails are categorised
              without AI.
            </span>
          </div>
        )}
        {rules.length > 0 && visibleRules.length === 0 && (
          <div className={parts.listEmpty}>No rules match “{ruleQuery.trim()}”.</div>
        )}
      </div>
    </section>
  );
}

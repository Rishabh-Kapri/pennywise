import { useMemo, useState } from 'react';
import { Plus } from '@phosphor-icons/react';
import type { Payee, PayeeRule } from '../types/payee.types';
import type { PayeeRuleInput } from '../store/payeeSlice';
import { testRules } from '../payeeUtils';
import { RuleEditor } from './RuleEditor';
import { RuleRow } from './RuleRow';
import { RuleTester } from './RuleTester';
import { Button, Chip, ChipGroup, Select } from '@/components/common';
import parts from './PayeeParts.module.css';
import styles from './RulesTable.module.css';

type RuleFilter = 'all' | 'EXACT' | 'PATTERN' | 'nocategory';
type RuleSort = 'match' | 'payee' | 'newest';

interface RulesViewProps {
  rules: PayeeRule[];
  payees: Payee[];
  categoryNameById: Record<string, string>;
  search: string;
  loading: boolean;
  saving: boolean;
  onOpenPayee: (payeeId: string) => void;
  onSaveRule: (input: PayeeRuleInput) => Promise<boolean>;
  onDeleteRule: (rule: PayeeRule) => void;
}

export function RulesView({
  rules,
  payees,
  categoryNameById,
  search,
  loading,
  saving,
  onOpenPayee,
  onSaveRule,
  onDeleteRule,
}: RulesViewProps) {
  const [filter, setFilter] = useState<RuleFilter>('all');
  const [sort, setSort] = useState<RuleSort>('match');
  const [editing, setEditing] = useState<string | null>(null);
  const [sample, setSample] = useState('');

  const test = useMemo(() => testRules(rules, sample.trim()), [rules, sample]);
  const matchedIds = useMemo(() => new Set(test.matches.map((rule) => rule.id)), [test]);

  const counts = useMemo(
    () => ({
      all: rules.length,
      EXACT: rules.filter((rule) => rule.matchType === 'EXACT').length,
      PATTERN: rules.filter((rule) => rule.matchType === 'PATTERN').length,
      nocategory: rules.filter((rule) => !rule.categoryId).length,
    }),
    [rules],
  );

  const visible = useMemo(() => {
    const query = search.trim().toLowerCase();
    return rules
      .filter((rule) => {
        if (filter === 'nocategory' && rule.categoryId) return false;
        if ((filter === 'EXACT' || filter === 'PATTERN') && rule.matchType !== filter) return false;
        if (!query) return true;
        return [rule.matchString, rule.payeeName, rule.categoryName].some((value) => value?.toLowerCase().includes(query));
      })
      .sort((a, b) => {
        // rules the tester matched float to the top, the winner first
        if (sample.trim()) {
          const rank = (rule: PayeeRule) => (rule.id === test.winner?.id ? 0 : matchedIds.has(rule.id) ? 1 : 2);
          const diff = rank(a) - rank(b);
          if (diff) return diff;
        }
        if (sort === 'payee') return (a.payeeName ?? '').localeCompare(b.payeeName ?? '') || a.matchString.localeCompare(b.matchString);
        if (sort === 'newest') return (b.createdAt ?? '').localeCompare(a.createdAt ?? '');
        return a.matchString.localeCompare(b.matchString, undefined, { sensitivity: 'base' });
      });
  }, [rules, search, filter, sort, sample, test, matchedIds]);

  const saveRule = async (input: PayeeRuleInput) => {
    if (await onSaveRule(input)) setEditing(null);
  };

  const editorProps = { payees, allRules: rules, categoryNameById, saving, onSave: saveRule, onCancel: () => setEditing(null) };

  return (
    <div className={styles.view}>
      <RuleTester
        sample={sample}
        onSampleChange={setSample}
        test={test}
        categoryNameById={categoryNameById}
      />

      <div className={styles.toolbar}>
        <ChipGroup role="tablist" aria-label="Filter rules">
          {(
            [
              ['all', 'All'],
              ['EXACT', 'Exact'],
              ['PATTERN', 'Pattern'],
              ['nocategory', 'No category'],
            ] as const
          )
            .filter(([id]) => id === 'all' || id === filter || counts[id] > 0)
            .map(([id, label]) => (
              <Chip
                key={id}
                role="tab"
                aria-selected={filter === id}
                active={filter === id}
                tone={id === 'nocategory' ? 'warning' : 'neutral'}
                count={counts[id]}
                onClick={() => setFilter(id)}
              >
                {label}
              </Chip>
            ))}
        </ChipGroup>
        <div className={styles.toolbarEnd}>
          <Select
            size="sm"
            value={sort}
            aria-label="Sort rules"
            onChange={(event) => setSort(event.target.value as RuleSort)}>
            <option value="match">Bank string</option>
            <option value="payee">Payee</option>
            <option value="newest">Newest</option>
          </Select>
          {editing !== 'new' && (
            <Button variant="primary" onClick={() => setEditing('new')}>
              <Plus size={15} weight="bold" /> New rule
            </Button>
          )}
        </div>
      </div>

      {editing === 'new' && <RuleEditor {...editorProps} />}

      <div className={`${parts.card} ${styles.table}`} role="table" aria-label="Payee rules">
        <div className={styles.head} role="row">
          <span role="columnheader">Bank string</span>
          <span role="columnheader">Payee</span>
          <span role="columnheader">Category</span>
          <span role="columnheader">Added</span>
          <span role="columnheader" className={styles.srOnly}>
            Actions
          </span>
        </div>
        <div className={styles.body}>
          {loading &&
            rules.length === 0 &&
            Array.from({ length: 6 }, (_, index) => <div key={index} className={parts.rowSkeleton} />)}
          {visible.map((rule) =>
            editing === rule.id ? (
              <div key={rule.id} className={styles.editRow}>
                <RuleEditor {...editorProps} rule={rule} payeeId={rule.payeeId} allowPayeeChange />
              </div>
            ) : (
              <RuleRow
                key={rule.id}
                rule={rule}
                categoryNameById={categoryNameById}
                tested={rule.id === test.winner?.id ? 'winner' : matchedIds.has(rule.id) ? 'matched' : undefined}
                onOpenPayee={() => onOpenPayee(rule.payeeId)}
                onEdit={() => setEditing(rule.id)}
                onDelete={() => onDeleteRule(rule)}
              />
            ),
          )}
          {!loading && visible.length === 0 && (
            <div className={parts.listEmpty}>
              {rules.length === 0
                ? 'No rules yet. Rules are learned when you correct an email transaction, or add one here.'
                : 'No rules match these filters.'}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

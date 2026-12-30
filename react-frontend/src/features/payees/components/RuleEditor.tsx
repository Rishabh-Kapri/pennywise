import { useMemo, useState } from 'react';
import { CheckCircle, Info, Warning, XCircle } from '@phosphor-icons/react';
import { CategoryDropdown } from '@/features/category/components/CategoryDropdown';
import { SearchSelect } from '@/components/common/pickers/SearchSelect';
import { useIsOrdinaryPayee } from '../hooks/useIsOrdinaryPayee';
import type { Payee, PayeeMatchType, PayeeRule } from '../types/payee.types';
import type { PayeeRuleInput } from '../store/payeeSlice';
import { hasWildcard, ruleMatches } from '../payeeUtils';
import { Button, Input, Segmented } from '@/components/common';
import parts from './PayeeParts.module.css';
import styles from './RuleEditor.module.css';

interface RuleEditorProps {
  /** the rule being edited; absent when adding */
  rule?: PayeeRule;
  /** fixed payee for a new rule; when absent the editor asks for one */
  payeeId?: string;
  /** show the payee picker even with a payee (editing: move the rule) */
  allowPayeeChange?: boolean;
  payees: Payee[];
  allRules: PayeeRule[];
  categoryNameById: Record<string, string>;
  saving: boolean;
  onSave: (input: PayeeRuleInput) => void;
  onCancel: () => void;
}

export function RuleEditor({
  rule,
  payeeId: fixedPayeeId,
  allowPayeeChange,
  payees,
  allRules,
  categoryNameById,
  saving,
  onSave,
  onCancel,
}: RuleEditorProps) {
  const isOrdinary = useIsOrdinaryPayee();
  const [matchString, setMatchString] = useState(rule?.matchString ?? '');
  const [matchType, setMatchType] = useState<PayeeMatchType>(rule?.matchType ?? 'EXACT');
  const [categoryId, setCategoryId] = useState(rule?.categoryId ?? '');
  const [payeeId, setPayeeId] = useState(rule?.payeeId ?? fixedPayeeId ?? '');
  const [sample, setSample] = useState('');

  const showPayeeField = allowPayeeChange || !fixedPayeeId;
  const trimmed = matchString.trim();
  const payeeItems = useMemo(
    () =>
      payees
        .filter((payee) => payee.id && isOrdinary(payee))
        .map((payee) => ({ id: payee.id!, name: payee.name }))
        .sort((a, b) => a.name.localeCompare(b.name)),
    [payees, isOrdinary],
  );
  const payeeName = payees.find((payee) => payee.id === payeeId)?.name ?? '';

  // match strings are unique per budget; the API upserts on them
  const conflict = useMemo(
    () => (trimmed ? allRules.find((other) => other.id !== rule?.id && other.matchString === trimmed) : undefined),
    [allRules, rule?.id, trimmed],
  );
  const isMove = Boolean(rule && payeeId && payeeId !== rule.payeeId);
  // a PATCH that collides with another rule's string fails on the unique key
  const blockingConflict = Boolean(conflict && rule && !isMove);
  const canSave = Boolean(trimmed && payeeId && !blockingConflict && !saving);

  const submit = () => {
    if (!canSave) return;
    onSave({
      ruleId: rule?.id,
      originalPayeeId: rule?.payeeId,
      originalMatchString: rule?.matchString,
      payeeId,
      matchString: trimmed,
      matchType,
      categoryId,
    });
  };

  const sampleMatches = sample && trimmed ? ruleMatches({ matchString: trimmed, matchType } as PayeeRule, sample) : null;

  return (
    <form
      className={styles.editor}
      onSubmit={(event) => {
        event.preventDefault();
        submit();
      }}
      onKeyDown={(event) => {
        if (event.key === 'Escape') {
          event.stopPropagation();
          onCancel();
        }
      }}>
      <div className={styles.grid}>
        <label className={parts.field}>
          <span>Bank string</span>
          <Input
            className={parts.mono}
            value={matchString}
            autoFocus
            spellCheck={false}
            placeholder={matchType === 'PATTERN' ? 'SWIGGY%' : 'swiggy@axisbank'}
            onChange={(event) => setMatchString(event.target.value)}
          />
        </label>

        <div className={parts.field}>
          <span>Match</span>
          <Segmented
            label="Match type"
            size="md"
            block
            value={matchType}
            onChange={setMatchType}
            options={[
              { value: 'EXACT', label: 'Exact' },
              { value: 'PATTERN', label: 'Pattern' },
            ]}
          />
        </div>

        {showPayeeField && (
          <div className={parts.field}>
            <span>{rule ? 'Payee' : 'Assign to payee'}</span>
            <SearchSelect
              value={payeeName}
              items={payeeItems}
              variant="form"
              placeholder="Choose a payee"
              emptyText="No payees match"
              onSelect={(item) => setPayeeId(item.id)}
            />
          </div>
        )}

        <div className={parts.field}>
          <span>Category</span>
          <CategoryDropdown
            variant="form"
            value={categoryId ? (categoryNameById[categoryId] ?? '') : ''}
            placeholder="No category"
            onClick={(id) => setCategoryId(id)}
          />
        </div>
      </div>

      <div className={styles.hints}>
        {matchType === 'PATTERN' ? (
          <p className={parts.hint}>
            <Info size={14} />
            <span>
              Case-insensitive. <code>%</code> matches any run of characters, <code>_</code> exactly one.
              {trimmed && !hasWildcard(trimmed) && ' No wildcard yet, so this only matches the whole string.'}
            </span>
          </p>
        ) : (
          <p className={parts.hint}>
            <Info size={14} />
            <span>Matches when the merchant name or UPI handle is exactly this, including case.</span>
          </p>
        )}
        {!categoryId && (
          <p className={parts.hintWarn}>
            <Warning size={14} />
            <span>Without a category the email pipeline skips this rule and falls back to AI.</span>
          </p>
        )}
        {conflict && (
          <p className={blockingConflict ? parts.hintError : parts.hintWarn}>
            <Warning size={14} />
            <span>
              {blockingConflict
                ? `Another rule, for ${conflict.payeeName ?? 'another payee'}, already uses this string.`
                : `Already a rule for ${conflict.payeeName ?? 'another payee'}; saving moves it here.`}
            </span>
          </p>
        )}
      </div>

      {matchType === 'PATTERN' && (
        <div className={styles.sampleRow}>
          <Input
            className={parts.mono}
            value={sample}
            spellCheck={false}
            placeholder="Try it on a bank string"
            onChange={(event) => setSample(event.target.value)}
          />
          {sampleMatches !== null &&
            (sampleMatches ? (
              <span className={parts.sampleYes}>
                <CheckCircle size={16} weight="fill" /> Matches
              </span>
            ) : (
              <span className={parts.sampleNo}>
                <XCircle size={16} weight="fill" /> No match
              </span>
            ))}
        </div>
      )}

      <div className={styles.actions}>
        <Button variant="ghost" onClick={onCancel}>
          Cancel
        </Button>
        <Button variant="primary" type="submit" disabled={!canSave}>
          {saving ? 'Saving…' : rule ? (isMove ? 'Save and move' : 'Save rule') : 'Add rule'}
        </Button>
      </div>
    </form>
  );
}

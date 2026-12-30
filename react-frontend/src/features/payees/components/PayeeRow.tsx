import { CaretRight, ListChecks } from '@phosphor-icons/react';
import { Pill } from '@/components/common';
import { formatBudgetAmount } from '@/utils/format';
import type { PayeeListRow } from '../payeeRows';
import { formatLastUsed } from '../payeeUtils';
import type { PayeeStats } from '../types/payee.types';
import { PayeeAvatar } from './PayeeAvatar';
import styles from './PayeeRow.module.css';

function Highlight({ text, query }: { text: string; query: string }) {
  const index = query ? text.toLowerCase().indexOf(query) : -1;
  if (index < 0) return <>{text}</>;
  return (
    <>
      {text.slice(0, index)}
      <mark>{text.slice(index, index + query.length)}</mark>
      {text.slice(index + query.length)}
    </>
  );
}

interface Props {
  row: PayeeListRow;
  stats?: PayeeStats;
  query: string;
  selected: boolean;
  /** Whether it can be ticked, to merge or delete it. */
  checkable: boolean;
  checked: boolean;
  /** Tick boxes stay visible once any row is ticked. */
  anyChecked: boolean;
  onSelect: () => void;
  onToggle: () => void;
}

export function PayeeRow({
  row: { payee, ruleHit },
  stats,
  query,
  selected,
  checkable,
  checked,
  anyChecked,
  onSelect,
  onToggle,
}: Props) {
  const isTransfer = Boolean(payee.transferAccountId);
  const lastUsed = formatLastUsed(stats?.lastUsed);
  const count = stats?.transactionCount ?? 0;

  return (
    <div
      role="option"
      aria-selected={selected}
      data-selected={selected}
      className={`${styles.row} ${selected ? styles.selected : ''} ${checked ? styles.checked : ''}`}
      onClick={onSelect}>
      {checkable ? (
        <input
          type="checkbox"
          className={`${styles.checkbox} ${anyChecked ? styles.checkboxVisible : ''}`}
          checked={checked}
          aria-label={`Select ${payee.name}`}
          onClick={(event) => event.stopPropagation()}
          onChange={onToggle}
        />
      ) : (
        <span className={styles.checkSpacer} />
      )}
      <PayeeAvatar name={payee.name} transfer={isTransfer} />
      <div className={styles.text}>
        <span className={styles.name}>
          <Highlight text={payee.name} query={query} />
        </span>
        <span className={styles.meta}>
          {ruleHit ? (
            <>
              Rule <code><Highlight text={ruleHit} query={query} /></code>
            </>
          ) : count > 0 ? (
            `${count} ${count === 1 ? 'transaction' : 'transactions'}${lastUsed ? ` · ${lastUsed}` : ''}`
          ) : isTransfer ? (
            'Account transfer'
          ) : (
            'Not used yet'
          )}
        </span>
      </div>
      <div className={styles.end}>
        {(stats?.totalOutflow ?? 0) > 0 && (
          <span className={styles.amount}>{formatBudgetAmount(stats!.totalOutflow)}</span>
        )}
        {(stats?.ruleCount ?? 0) > 0 && (
          <Pill tone="accent" size="sm" title={`${stats!.ruleCount} rules`}>
            <ListChecks size={12} weight="bold" />
            {stats!.ruleCount}
          </Pill>
        )}
      </div>
      <CaretRight size={14} className={styles.caret} />
    </div>
  );
}

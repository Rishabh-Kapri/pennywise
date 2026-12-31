import { ArrowLeft, GitMerge, ListMagnifyingGlass, Trash } from '@phosphor-icons/react';
import { formatBudgetAmount, formatCount } from '@/utils/format';
import { getLocaleDate } from '@/utils/date.utils';
import { useIsOrdinaryPayee } from '../hooks/useIsOrdinaryPayee';
import type { Payee, PayeeRule, PayeeStats } from '../types/payee.types';
import type { PayeeRuleInput } from '../store/payeeSlice';
import { formatLastUsed } from '../payeeUtils';
import { PayeeAvatar } from './PayeeAvatar';
import { PayeeName } from './PayeeName';
import { PayeeRules } from './PayeeRules';
import { Button, IconButton } from '@/components/common';
import styles from './PayeeDetail.module.css';

interface PayeeDetailProps {
  payee: Payee;
  stats?: PayeeStats;
  rules: PayeeRule[];
  allRules: PayeeRule[];
  payees: Payee[];
  categoryNameById: Record<string, string>;
  saving: boolean;
  onBack: () => void;
  onRename: (name: string) => Promise<boolean>;
  onDelete: () => void;
  onMerge: () => void;
  onViewTransactions: () => void;
  onSaveRule: (input: PayeeRuleInput) => Promise<boolean>;
  onDeleteRule: (rule: PayeeRule) => void;
}

export function PayeeDetail({
  payee,
  stats,
  rules,
  allRules,
  payees,
  categoryNameById,
  saving,
  onBack,
  onRename,
  onDelete,
  onMerge,
  onViewTransactions,
  onSaveRule,
  onDeleteRule,
}: PayeeDetailProps) {
  const isTransfer = Boolean(payee.transferAccountId);
  const isOrdinary = useIsOrdinaryPayee()(payee);
  const count = stats?.transactionCount ?? 0;
  const topCategory = stats?.topCategoryId ? categoryNameById[stats.topCategoryId] : undefined;

  return (
    <div className={styles.detail}>
      <button type="button" className={styles.backButton} onClick={onBack}>
        <ArrowLeft size={16} /> All payees
      </button>

      <header className={styles.header}>
        <PayeeAvatar name={payee.name} transfer={isTransfer} size="lg" />
        <div className={styles.title}>
          <PayeeName name={payee.name} canRename={!isTransfer} saving={saving} onRename={onRename} />
          <p>
            {isTransfer
              ? 'Transfer payee. It belongs to an account, so it can’t be renamed, merged or deleted here.'
              : !isOrdinary
                ? 'Marks your accounts’ opening balances, so reports keep them out of income. It can’t be merged, deleted or given rules.'
                : payee.createdAt && !payee.createdAt.startsWith('0001')
                  ? `Added ${getLocaleDate(payee.createdAt, { day: 'numeric', month: 'short', year: 'numeric' })}`
                  : 'Payee'}
          </p>
        </div>
        <div className={styles.actions}>
          <Button variant="secondary" onClick={onViewTransactions} disabled={count === 0}>
            <ListMagnifyingGlass size={16} /> Transactions
          </Button>
          {isOrdinary && (
            <>
              <Button variant="secondary" onClick={onMerge}>
                <GitMerge size={16} /> Merge
              </Button>
              <IconButton
                label="Delete payee"
                variant="dangerGhost"
                size="sm"
                icon={<Trash size={16} />}
                onClick={onDelete}
              />
            </>
          )}
        </div>
      </header>

      <dl className={styles.stats}>
        <div>
          <dt>Transactions</dt>
          <dd>{formatCount(count)}</dd>
        </div>
        <div>
          <dt>Spent</dt>
          <dd>{formatBudgetAmount(stats?.totalOutflow ?? 0)}</dd>
        </div>
        {(stats?.totalInflow ?? 0) > 0 && (
          <div>
            <dt>Received</dt>
            <dd className={styles.positive}>{formatBudgetAmount(stats!.totalInflow)}</dd>
          </div>
        )}
        <div>
          <dt>Last used</dt>
          <dd>{formatLastUsed(stats?.lastUsed) ?? '—'}</dd>
        </div>
        <div>
          <dt>Usually</dt>
          <dd title={topCategory}>{topCategory ?? '—'}</dd>
        </div>
      </dl>

      {isOrdinary && (
        <PayeeRules
          payeeId={payee.id}
          rules={rules}
          allRules={allRules}
          payees={payees}
          categoryNameById={categoryNameById}
          saving={saving}
          onSaveRule={onSaveRule}
          onDeleteRule={onDeleteRule}
        />
      )}
    </div>
  );
}

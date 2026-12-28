import { SparkleIcon } from '@phosphor-icons/react';
import { useAppSelector } from '@/app/hooks';
import { DateDropdown } from '@/components/common/pickers/DateDropdown';
import { AccountDropdown } from '@/features/accounts/components/AccountDropdown';
import { AccountLogo } from '@/features/accounts/components/BankLogo/AccountLogo';
import { PayeeDropdown } from '@/features/payees/components/PayeeDropdown';
import { getLocaleDate } from '@/utils/date.utils';
import { formatAmount, formatPoints } from '@/utils/format';
import { isSplit } from '../../split';
import type { Transaction, TransactionSource } from '../../types/transaction.types';
import { formatSourceTime, transactionTime } from '../../utils/sourceTime';
import { isMoneyIn } from '../../utils/amount';
import { CategoryField } from './CategoryField';
import { Fact } from './Fact';
import parts from './PanelParts.module.css';

/** The reward points card statements printed for this transaction, if any. */
function rewardPoints(sources: TransactionSource[]): { points: number; statements: number } | null {
  const withPoints = sources.filter((source) => source.rewardPoints !== undefined && source.rewardPoints !== null);
  if (withPoints.length === 0) return null;
  return {
    points: withPoints.reduce((sum, source) => sum + (source.rewardPoints ?? 0), 0),
    statements: withPoints.length,
  };
}

/** "Mar 4, 2026 · HDFC Savings · -₹5,000" */
function describeLinked(txn: Transaction) {
  const date = getLocaleDate(txn.date, { month: 'short', day: 'numeric', year: 'numeric' }, ['en-US']);
  const amount = formatAmount(Number(txn.inflow) || Number(txn.outflow) || 0);
  return `${date} · ${txn.payeeName || txn.accountName || 'Transaction'} · ${isMoneyIn(txn) ? '+' : '-'}${amount}`;
}

/** The other side of a transfer. */
function TransferFacts({ txn }: { txn: Transaction }) {
  const account = useAppSelector((state) => state.accounts.allAccounts.find(({ id }) => id === txn.transferAccountId));
  const linked = useAppSelector((state) =>
    state.transactions.transactions.find(({ id }) => id === txn.transferTransactionId),
  );

  return (
    <>
      <Fact label={`Transfer ${isMoneyIn(txn) ? 'from' : 'to'}`} className="">
        {account ? account.name : txn.transferAccountId || '-'}
      </Fact>
      <Fact label="Linked">{linked ? describeLinked(linked) : txn.transferTransactionId || '-'}</Fact>
    </>
  );
}

interface Props {
  txn: Transaction;
  sources: TransactionSource[];
  isTransfer: boolean;
  onChange: (changes: Partial<Transaction>) => void;
}

/** Who, what, when and where: each edited in place. */
export function TransactionFacts({ txn, sources, isTransfer, onChange }: Props) {
  // the list already carries it; the sources cover a row opened before it did
  const time = formatSourceTime(txn.occurredAt) || transactionTime(sources);
  const rewards = rewardPoints(sources);

  return (
    <dl className={parts.facts}>
      <Fact label="Payee" className={parts.factEditable}>
        <PayeeDropdown
          value={txn.payeeName}
          onClick={(payeeId, payeeName) => onChange({ payeeId, payeeName })}
          variant="ghost"
        />
      </Fact>
      <Fact label="Category" className={parts.factControl} stacked={isSplit(txn.categoryParts)}>
        <CategoryField txn={txn} variant="inline" onChange={onChange} />
      </Fact>
      <Fact label="Date" className={parts.factEditable}>
        {time && (
          <span className={parts.timeHint} title="Time from the bank's message">
            {time}
          </span>
        )}
        <DateDropdown value={txn.date} onClick={(date) => onChange({ date })} variant="ghost" />
      </Fact>
      <Fact label="Account" className={parts.factEditable}>
        <AccountLogo accountId={txn.accountId} name={txn.accountName} size="sm" />
        <AccountDropdown
          value={txn.accountName}
          onClick={(accountId, accountName) => onChange({ accountId, accountName })}
          variant="ghost"
        />
      </Fact>
      {rewards && (
        <Fact
          label="Rewards"
          className={`${parts.rewards} ${rewards.points < 0 ? parts.rewardsReversed : ''}`}
          title={`Printed on ${rewards.statements === 1 ? 'a card statement' : `${rewards.statements} card statements`}`}>
          <SparkleIcon size={14} weight="fill" aria-hidden="true" />
          {formatPoints(rewards.points)}
        </Fact>
      )}
      {isTransfer && <TransferFacts txn={txn} />}
    </dl>
  );
}

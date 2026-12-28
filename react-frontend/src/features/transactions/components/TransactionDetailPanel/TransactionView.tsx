import { CheckIcon, XIcon } from '@phosphor-icons/react';
import { useAppSelector } from '@/app/hooks';
import { Button } from '@/components/common';
import { CardEMI } from '@/features/emi/CardEMI';
import { ExpectBack } from '@/features/owed/ExpectBack';
import { Payer } from '@/features/sharing/components/Household';
import { useTransactionPart } from '../../hooks/useTransactionPart';
import { TransactionStatus, type Transaction, type TransactionLocationDTO, type TransactionSource } from '../../types/transaction.types';
import { AdvancedDetails } from './AdvancedDetails';
import { AmountHero } from './AmountHero';
import { TagsSection } from './TagsSection';
import { TransactionDocumentsSection } from './TransactionDocumentsSection';
import { TransactionFacts } from './TransactionFacts';
import { TransactionLocationSection } from './TransactionLocationSection';
import { TransactionSources } from './TransactionSources';
import { TransferConfirmation } from './TransferConfirmation';
import parts from './PanelParts.module.css';
import styles from './TransactionView.module.css';

export type ReviewedStatus = typeof TransactionStatus.APPROVED | typeof TransactionStatus.REJECTED;

function ReviewActions({ onStatusChange }: { onStatusChange: (status: ReviewedStatus) => void }) {
  return (
    <div className={styles.reviewActions}>
      <Button
        variant="primary"
        onClick={() => onStatusChange(TransactionStatus.APPROVED)}
        aria-label="Approve transaction">
        <CheckIcon size={15} weight="bold" />
        Approve
      </Button>
      <Button
        variant="secondary"
        onClick={() => onStatusChange(TransactionStatus.REJECTED)}
        aria-label="Reject transaction">
        <XIcon size={15} weight="bold" />
        Reject
      </Button>
    </div>
  );
}

interface Props {
  txn: Transaction;
  onChange: (changes: Partial<Transaction>) => void;
  onLocationChange: (location: TransactionLocationDTO) => Promise<void>;
  onStatusChange: (status: ReviewedStatus) => void;
  onPayerSaved: (id: string, version: number) => void;
}

/** A saved transaction's details. */
export function TransactionView({ txn, onChange, onStatusChange, onLocationChange, onPayerSaved }: Props) {
  const isCard = useAppSelector((state) =>
    state.accounts.allAccounts.some(({ id, type }) => id === txn.accountId && type === 'creditCard'),
  );
  const { data, isLoading, error } = useTransactionPart<TransactionSource[]>(
    txn.id && `transactions/${txn.id}/sources`,
    'Failed to load sources',
  );
  const sources = data ?? [];
  const isTransfer = Boolean(txn.transferAccountId || txn.transferTransactionId);

  return (
    <div className={parts.body}>
      <section className={parts.hero}>
        <AmountHero txn={txn} onChange={onChange} />
        {txn.status === TransactionStatus.UNAPPROVED && <ReviewActions onStatusChange={onStatusChange} />}
      </section>

      <TransactionFacts txn={txn} sources={sources} isTransfer={isTransfer} onChange={onChange} />

      {!isTransfer && txn.id && <Payer key={txn.id + String(txn.version)} id={txn.id} onSaved={onPayerSaved} />}
      {txn.id && !isTransfer && isCard && (
        <CardEMI key={`emi-${txn.id}-${txn.version}`} id={txn.id} canConvert={Number(txn.outflow) > 0} />
      )}
      {txn.id && (
        <ExpectBack
          key={`back-${txn.id}-${txn.version}`}
          id={txn.id}
          amount={(Number(txn.inflow) || 0) - (Number(txn.outflow) || 0)}
          payee={txn.payeeName ?? ''}
        />
      )}
      {isTransfer && txn.id && <TransferConfirmation key={txn.id} id={txn.id} />}

      <TagsSection txn={txn} onChange={onChange} />

      <section className={parts.section}>
        <label htmlFor={`transaction-note-${txn.id}`} className={parts.sectionTitle}>
          Notes
        </label>
        <textarea
          id={`transaction-note-${txn.id}`}
          className={styles.notesInput}
          placeholder="Anything you'd like to remember about this?"
          value={txn.note ?? ''}
          onChange={(event) => onChange({ note: event.target.value })}
        />
      </section>

      <TransactionDocumentsSection txn={txn} onChange={onChange} />

      <TransactionLocationSection txn={txn} onSave={onLocationChange} />

      <AdvancedDetails
        txn={txn}
        sources={<TransactionSources sources={sources} isLoading={isLoading} error={error} />}
      />
    </div>
  );
}

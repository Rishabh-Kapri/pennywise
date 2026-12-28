import { useState, type ReactNode } from 'react';
import { ReceiptIcon, TrashIcon as Trash2, XIcon } from '@phosphor-icons/react';
import { Button, IconButton } from '@/components/common';
import { AccountLogo } from '@/features/accounts/components/BankLogo/AccountLogo';
import type { Transaction, TransactionLocationDTO } from '../../types/transaction.types';
import { AddTransactionForm } from './AddTransactionForm';
import { TransactionView, type ReviewedStatus } from './TransactionView';
import styles from './TransactionDetailPanel.module.css';

function PanelFrame({
  leading,
  eyebrow,
  title,
  onClose,
  children,
  footer,
}: {
  leading: ReactNode;
  eyebrow: string;
  title: string;
  onClose: () => void;
  children: ReactNode;
  footer: ReactNode;
}) {
  return (
    <div className={styles.panel} aria-label={`${title} details`} role="region">
      <header className={styles.panelHeader}>
        <div className={styles.headingRow}>
          {leading}
          <div className={styles.heading}>
            <span className={styles.eyebrow}>{eyebrow}</span>
            <h2 className={styles.title}>{title}</h2>
          </div>
        </div>
        <IconButton
          label="Close"
          size="sm"
          className={styles.closeButton}
          icon={<XIcon size={18} />}
          onClick={onClose}
        />
      </header>
      {children}
      <footer className={styles.panelFooter}>
        {footer}
      </footer>
    </div>
  );
}

interface Props {
  txn: Transaction;
  isAddingNew: boolean;
  onChange: (changes: Partial<Transaction>) => void;
  onSave: () => void;
  onDelete: () => void;
  onClose: () => void;
  onLocationChange: (location: TransactionLocationDTO) => Promise<void>;
  onStatusChange: (status: ReviewedStatus) => void;
  onPayerSaved: (id: string, version: number) => void;
}

export function TransactionDetailPanel({
  txn,
  isAddingNew,
  onChange,
  onSave,
  onDelete,
  onClose,
  onStatusChange,
  onLocationChange,
  onPayerSaved,
}: Props) {
  const [savingLocation, setSavingLocation] = useState(false);
  const saveButton = (
    <Button variant="primary" onClick={onSave} disabled={savingLocation}>
      Save
    </Button>
  );

  if (isAddingNew) {
    return (
      <PanelFrame
        leading={
          <span className={styles.headerIcon}>
            <ReceiptIcon size={19} weight="fill" />
          </span>
        }
        eyebrow="New transaction"
        title={txn.payeeName || 'Add a transaction'}
        onClose={onClose}
        footer={
          <>
            <Button variant="secondary" onClick={onClose}>
              Cancel
            </Button>
            {saveButton}
          </>
        }>
        <AddTransactionForm txn={txn} onChange={onChange} />
      </PanelFrame>
    );
  }

  return (
    <PanelFrame
      leading={<AccountLogo accountId={txn.accountId} name={txn.accountName} size="md" />}
      eyebrow={txn.accountName || 'Transaction'}
      title={txn.payeeName || 'Transaction'}
      onClose={onClose}
      footer={
        <>
          <Button variant="dangerGhost" className={styles.deleteBtn} onClick={onDelete} disabled={savingLocation}>
            <Trash2 size={16} />
            Delete
          </Button>
          {saveButton}
        </>
      }>
      <TransactionView
        txn={txn}
        onChange={onChange}
        onStatusChange={onStatusChange}
        onPayerSaved={onPayerSaved}
        onLocationChange={async (location) => {
          setSavingLocation(true);
          try {
            await onLocationChange(location);
          } finally {
            setSavingLocation(false);
          }
        }}
      />
    </PanelFrame>
  );
}

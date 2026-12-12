import { type ReactNode, useEffect, useMemo, useState } from 'react';
import { Plus, Trash, Warning, X } from '@phosphor-icons/react';
import { Modal } from '@/components/common/Modal/Modal';
import type { Payee } from '../types/payee.types';
import { normalizePayeeName } from '../payeeUtils';
import { Button, Input } from '@/components/common';
import styles from './Payees.module.css';

interface ConfirmDeleteProps {
  isOpen: boolean;
  title: string;
  body: ReactNode;
  confirmLabel: string;
  saving: boolean;
  /** offered instead of deleting, e.g. merging a payee that still has transactions */
  alternative?: { label: string; onClick: () => void };
  onClose: () => void;
  onConfirm: () => void;
}

export function ConfirmDeleteDialog({
  isOpen,
  title,
  body,
  confirmLabel,
  saving,
  alternative,
  onClose,
  onConfirm,
}: ConfirmDeleteProps) {
  return (
    <Modal isOpen={isOpen} onClose={onClose} className={styles.dialog}>
      <header className={styles.modalHeader}>
        <span className={`${styles.modalIcon} ${styles.modalIconDanger}`}>
          <Trash size={20} />
        </span>
        <div>
          <h2>{title}</h2>
          <div className={styles.modalBodyText}>{body}</div>
        </div>
      </header>
      <footer className={styles.modalFooter}>
        <Button variant="ghost" onClick={onClose}>
          Cancel
        </Button>
        {alternative && (
          <Button variant="secondary" onClick={alternative.onClick}>
            {alternative.label}
          </Button>
        )}
        <Button variant="danger" disabled={saving} autoFocus onClick={onConfirm}>
          {saving ? 'Deleting…' : confirmLabel}
        </Button>
      </footer>
    </Modal>
  );
}

interface NewPayeeDialogProps {
  isOpen: boolean;
  payees: Payee[];
  saving: boolean;
  onClose: () => void;
  onCreate: (name: string) => void;
  onOpenExisting: (id: string) => void;
}

export function NewPayeeDialog({ isOpen, payees, saving, onClose, onCreate, onOpenExisting }: NewPayeeDialogProps) {
  const [name, setName] = useState('');

  useEffect(() => {
    if (isOpen) setName('');
  }, [isOpen]);

  // catch "Swiggy" when "SWIGGY*BLR" already exists, before it becomes a duplicate
  const lookalike = useMemo(() => {
    const key = normalizePayeeName(name);
    if (key.length < 3) return undefined;
    return payees.find((payee) => payee.id && !payee.transferAccountId && normalizePayeeName(payee.name) === key);
  }, [name, payees]);
  const exact = lookalike && lookalike.name.trim().toLowerCase() === name.trim().toLowerCase();

  return (
    <Modal isOpen={isOpen} onClose={onClose} className={styles.dialog}>
      <form
        className={styles.newPayeeForm}
        onSubmit={(event) => {
          event.preventDefault();
          if (name.trim() && !exact && !saving) onCreate(name.trim());
        }}>
        <header className={styles.modalHeader}>
          <span className={styles.modalIcon}>
            <Plus size={20} />
          </span>
          <div>
            <h2>New payee</h2>
            <p>Add rules afterwards so bank emails find it automatically.</p>
          </div>
          <Button variant="ghost" size="sm" iconOnly aria-label="Close" onClick={onClose}>
            <X size={16} />
          </Button>
        </header>
        <label className={styles.field}>
          <span>Name</span>
          <Input value={name} autoFocus placeholder="e.g. Swiggy" onChange={(event) => setName(event.target.value)} />
        </label>
        {lookalike && (
          <p className={exact ? styles.hintError : styles.hintWarn}>
            <Warning size={14} />
            <span>
              {exact ? 'A payee with this name already exists: ' : 'Looks like an existing payee: '}
              <Button variant="link" onClick={() => onOpenExisting(lookalike.id!)}>
                {lookalike.name}
              </Button>
            </span>
          </p>
        )}
        <footer className={styles.modalFooter}>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="primary" type="submit" disabled={!name.trim() || exact || saving}>
            {saving ? 'Adding…' : 'Add payee'}
          </Button>
        </footer>
      </form>
    </Modal>
  );
}

import { useEffect, useMemo, useState } from 'react';
import { Plus, Warning } from '@phosphor-icons/react';
import { Button, Input, Modal } from '@/components/common';
import { normalizePayeeName } from '../payeeUtils';
import type { Payee } from '../types/payee.types';
import { DialogHeader } from './DialogHeader';
import dialog from './PayeeDialog.module.css';
import parts from './PayeeParts.module.css';

interface Props {
  isOpen: boolean;
  payees: Payee[];
  saving: boolean;
  onClose: () => void;
  onCreate: (name: string) => void;
  onOpenExisting: (id: string) => void;
}

export function NewPayeeDialog({ isOpen, payees, saving, onClose, onCreate, onOpenExisting }: Props) {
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
    <Modal isOpen={isOpen} onClose={onClose} className={dialog.dialog}>
      <form
        className={dialog.form}
        onSubmit={(event) => {
          event.preventDefault();
          if (name.trim() && !exact && !saving) onCreate(name.trim());
        }}>
        <DialogHeader icon={<Plus size={20} />} title="New payee" onClose={onClose}>
          <p>Add rules afterwards so bank emails find it automatically.</p>
        </DialogHeader>
        <label className={parts.field}>
          <span>Name</span>
          <Input value={name} autoFocus placeholder="e.g. Swiggy" onChange={(event) => setName(event.target.value)} />
        </label>
        {lookalike && (
          <p className={exact ? parts.hintError : parts.hintWarn}>
            <Warning size={14} />
            <span>
              {exact ? 'A payee with this name already exists: ' : 'Looks like an existing payee: '}
              <Button variant="link" onClick={() => onOpenExisting(lookalike.id!)}>
                {lookalike.name}
              </Button>
            </span>
          </p>
        )}
        <footer className={dialog.footer}>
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

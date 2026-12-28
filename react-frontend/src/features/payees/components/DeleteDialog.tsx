import type { ReactNode } from 'react';
import { Trash } from '@phosphor-icons/react';
import { Button, Modal } from '@/components/common';
import type { Payee, PayeeRule, PayeeStats } from '../types/payee.types';
import { DialogHeader } from './DialogHeader';
import dialog from './PayeeDialog.module.css';

export type PendingDelete = { kind: 'payees'; ids: string[] } | { kind: 'rule'; rule: PayeeRule };

interface Copy {
  title: string;
  body: ReactNode;
  confirmLabel: string;
  /** Whether merging would keep something that deleting loses. */
  canMerge?: boolean;
}

const describeRule = (rule: PayeeRule): Copy => ({
  title: 'Delete this rule?',
  body: (
    <p>
      Bank strings matching <code>{rule.matchString}</code> will no longer go straight to{' '}
      {rule.payeeName ?? 'this payee'}. Existing transactions don’t change.
    </p>
  ),
  confirmLabel: 'Delete rule',
});

function describePayees(targets: Payee[], statsById: Record<string, PayeeStats>): Copy {
  const txns = targets.reduce((sum, payee) => sum + (statsById[payee.id!]?.transactionCount ?? 0), 0);
  const ruleCount = targets.reduce((sum, payee) => sum + (statsById[payee.id!]?.ruleCount ?? 0), 0);
  const single = targets.length === 1 ? targets[0] : undefined;
  return {
    title: single ? `Delete ${single.name}?` : `Delete ${targets.length} payees?`,
    body: (
      <>
        {txns > 0 ? (
          <p>
            {txns} {txns === 1 ? 'transaction keeps' : 'transactions keep'} the name, but it can’t be picked again.
            Merging moves them to another payee instead.
          </p>
        ) : (
          <p>{single ? 'It has' : 'They have'} no transactions.</p>
        )}
        {ruleCount > 0 && (
          <p>
            {ruleCount} {ruleCount === 1 ? 'rule stops' : 'rules stop'} matching bank emails.
          </p>
        )}
      </>
    ),
    confirmLabel: single ? 'Delete payee' : `Delete ${targets.length} payees`,
    canMerge: txns > 0,
  };
}

interface Props {
  /** What to delete; null closes the dialog. */
  pending: PendingDelete | null;
  payees: Payee[];
  statsById: Record<string, PayeeStats>;
  saving: boolean;
  onClose: () => void;
  onConfirm: () => void;
  onMergeInstead: (ids: string[]) => void;
}

export function DeleteDialog({ pending, payees, statsById, saving, onClose, onConfirm, onMergeInstead }: Props) {
  if (!pending) return null;
  const { title, body, confirmLabel, canMerge } =
    pending.kind === 'rule'
      ? describeRule(pending.rule)
      : describePayees(
          pending.ids.flatMap((id) => payees.find((payee) => payee.id === id) ?? []),
          statsById,
        );

  return (
    <Modal isOpen onClose={onClose} className={dialog.dialog}>
      <DialogHeader danger icon={<Trash size={20} />} title={title}>
        <div className={dialog.bodyText}>{body}</div>
      </DialogHeader>
      <footer className={dialog.footer}>
        <Button variant="ghost" onClick={onClose}>
          Cancel
        </Button>
        {pending.kind === 'payees' && canMerge && (
          <Button variant="secondary" onClick={() => onMergeInstead(pending.ids)}>
            Merge instead
          </Button>
        )}
        <Button variant="danger" disabled={saving} autoFocus onClick={onConfirm}>
          {saving ? 'Deleting…' : confirmLabel}
        </Button>
      </footer>
    </Modal>
  );
}

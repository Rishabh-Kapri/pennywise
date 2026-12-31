import { useEffect, useMemo, useState } from 'react';
import { GitMerge, Warning, X } from '@phosphor-icons/react';
import { Modal } from '@/components/common/Modal/Modal';
import { SearchSelect } from '@/components/common/pickers/SearchSelect';
import { useIsOrdinaryPayee } from '../hooks/useIsOrdinaryPayee';
import type { Payee, PayeeStats } from '../types/payee.types';
import { formatLastUsed } from '../payeeUtils';
import { DialogHeader } from './DialogHeader';
import { PayeeAvatar } from './PayeeAvatar';
import { Button, Chip, IconButton, Input, Pill } from '@/components/common';
import dialog from './PayeeDialog.module.css';
import parts from './PayeeParts.module.css';
import styles from './MergePayeesModal.module.css';

interface MergePayeesModalProps {
  isOpen: boolean;
  /** payees to start with; one id opens it as "merge this into…" */
  initialIds: string[];
  suggestedTargetId?: string;
  payees: Payee[];
  statsById: Record<string, PayeeStats>;
  saving: boolean;
  onClose: () => void;
  onConfirm: (targetId: string, sourceIds: string[], name: string) => void;
}

export function MergePayeesModal({
  isOpen,
  initialIds,
  suggestedTargetId,
  payees,
  statsById,
  saving,
  onClose,
  onConfirm,
}: MergePayeesModalProps) {
  const isOrdinary = useIsOrdinaryPayee();
  const [ids, setIds] = useState<string[]>(initialIds);
  const [targetId, setTargetId] = useState('');
  const [name, setName] = useState('');

  const byId = useMemo(() => new Map(payees.map((payee) => [payee.id!, payee])), [payees]);
  const usage = (id: string) => statsById[id]?.transactionCount ?? 0;

  useEffect(() => {
    if (!isOpen) return;
    const valid = initialIds.filter((id) => {
      const payee = byId.get(id);
      return payee && isOrdinary(payee);
    });
    // keep the most used payee unless told otherwise; ties go to the shorter name
    const target =
      suggestedTargetId && valid.includes(suggestedTargetId)
        ? suggestedTargetId
        : ([...valid].sort(
            (a, b) => usage(b) - usage(a) || (byId.get(a)?.name.length ?? 0) - (byId.get(b)?.name.length ?? 0),
          )[0] ?? '');
    setIds(valid);
    setTargetId(target);
    setName(byId.get(target)?.name ?? '');
    // reset only when the dialog opens
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isOpen]);

  const chosen = ids.map((id) => byId.get(id)).filter((payee): payee is Payee => Boolean(payee));
  const sources = chosen.filter((payee) => payee.id !== targetId);
  const target = byId.get(targetId);

  const moved = sources.reduce(
    (sum, payee) => ({
      transactions: sum.transactions + usage(payee.id!),
      rules: sum.rules + (statsById[payee.id!]?.ruleCount ?? 0),
    }),
    { transactions: 0, rules: 0 },
  );

  const addable = useMemo(
    () =>
      // Closed, it's still rendered with the page, and sorting names is slow the first time.
      (isOpen ? payees : [])
        .filter((payee) => payee.id && isOrdinary(payee) && !ids.includes(payee.id))
        .map((payee) => ({ id: payee.id!, name: payee.name }))
        .sort((a, b) => a.name.localeCompare(b.name)),
    [isOpen, payees, ids, isOrdinary],
  );

  const pickTarget = (id: string) => {
    // follow the new target's name unless the user typed their own
    if (!name.trim() || name === target?.name) setName(byId.get(id)?.name ?? '');
    setTargetId(id);
  };

  const remove = (id: string) => {
    const next = ids.filter((other) => other !== id);
    setIds(next);
    if (id === targetId && next[0]) pickTarget(next[0]);
  };

  const nameOptions = [...new Set(chosen.map((payee) => payee.name))];
  const canMerge = Boolean(target && sources.length > 0 && name.trim() && !saving);

  return (
    <Modal isOpen={isOpen} onClose={onClose} className={`${dialog.dialog} ${styles.modal}`}>
      <DialogHeader icon={<GitMerge size={20} />} title="Merge payees" onClose={onClose}>
        <p>Pick the payee to keep. Everything from the others moves onto it, and they are deleted.</p>
      </DialogHeader>

      <div className={styles.list} role="radiogroup" aria-label="Payee to keep">
        {chosen.map((payee) => {
          const id = payee.id!;
          const stats = statsById[id];
          const isTarget = id === targetId;
          const lastUsed = formatLastUsed(stats?.lastUsed);
          return (
            <label key={id} className={`${styles.item} ${isTarget ? styles.target : ''}`}>
              <input type="radio" name="merge-target" checked={isTarget} onChange={() => pickTarget(id)} />
              <PayeeAvatar name={payee.name} />
              <span className={styles.itemText}>
                <strong>{payee.name}</strong>
                <span>
                  {usage(id)} {usage(id) === 1 ? 'transaction' : 'transactions'} · {stats?.ruleCount ?? 0}{' '}
                  {(stats?.ruleCount ?? 0) === 1 ? 'rule' : 'rules'}
                  {lastUsed ? ` · ${lastUsed}` : ''}
                </span>
              </span>
              <Pill tone={isTarget ? 'accent' : 'neutral'} variant={isTarget ? 'solid' : 'soft'}>
                {isTarget ? 'Keep' : 'Merge in'}
              </Pill>
              {chosen.length > 1 && (
                <IconButton
                  label={`Leave ${payee.name} out`}
                  size="sm"
                  icon={<X size={14} />}
                  onClick={(event) => {
                    event.preventDefault();
                    remove(id);
                  }}
                />
              )}
            </label>
          );
        })}
      </div>

      <div className={parts.field}>
        <span>Add another payee</span>
        <SearchSelect
          key={ids.length}
          value=""
          items={addable}
          variant="form"
          placeholder="Search payees"
          emptyText="No other payees"
          onSelect={(item) => {
            setIds((prev) => [...prev, item.id]);
            if (!targetId) pickTarget(item.id);
          }}
        />
      </div>

      <div className={parts.field}>
        <span>Name after merge</span>
        <Input value={name} onChange={(event) => setName(event.target.value)} />
        {nameOptions.length > 1 && (
          <div className={styles.nameOptions}>
            {nameOptions.map((option) => (
              <Chip key={option} active={option === name} onClick={() => setName(option)}>
                {option}
              </Chip>
            ))}
          </div>
        )}
      </div>

      {target && sources.length > 0 ? (
        <div className={styles.summary}>
          <p>
            <strong>{moved.transactions}</strong> {moved.transactions === 1 ? 'transaction' : 'transactions'} and{' '}
            <strong>{moved.rules}</strong> {moved.rules === 1 ? 'rule' : 'rules'} move to <strong>{name.trim() || target.name}</strong>,
            along with recurring schedules and what the AI has learned about{' '}
            {sources.length === 1 ? 'that payee' : 'those payees'}.
          </p>
          <p className={parts.hintWarn}>
            <Warning size={14} />
            <span>
              {sources.map((payee) => payee.name).join(', ')} will be deleted. This can’t be undone.
            </span>
          </p>
        </div>
      ) : (
        <p className={styles.hint}>Add at least one more payee to merge.</p>
      )}

      <footer className={dialog.footer}>
        <Button variant="ghost" onClick={onClose}>
          Cancel
        </Button>
        <Button
          variant="primary"
          disabled={!canMerge}
          onClick={() => onConfirm(targetId, sources.map((payee) => payee.id!), name.trim())}>
          {saving ? 'Merging…' : chosen.length > 1 ? `Merge ${chosen.length} payees` : 'Merge'}
        </Button>
      </footer>
    </Modal>
  );
}

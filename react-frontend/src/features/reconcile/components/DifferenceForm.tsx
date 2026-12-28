import { useState } from 'react';
import { CircleNotch, Plus } from '@phosphor-icons/react';
import { Button } from '@/components/common';
import { CategoryDropdown } from '@/features/category/components/CategoryDropdown';
import { attempt, toast } from '@/utils';
import { formatDecimal } from '@/utils/format';
import { signedText } from '../rowText';
import type { StatementDifferenceRequest } from '../types/reconcile.types';
import styles from './DifferenceForm.module.css';
import parts from './StatementParts.module.css';

/**
 * A linked row whose transactions don't add up to it: book the difference
 * (cashback used, a fee) as its own transaction on the account, linked to
 * the row too. It's created unapproved, like rows added from the statement.
 */
export function DifferenceForm({
  difference,
  onAdd,
}: {
  /** row amount minus the linked transactions' */
  difference: number;
  onAdd: (body: StatementDifferenceRequest) => Promise<void>;
}) {
  const [payeeName, setPayeeName] = useState('');
  const [category, setCategory] = useState<{ id: string; name: string }>({ id: '', name: '' });
  const [busy, setBusy] = useState(false);

  const add = async () => {
    setBusy(true);
    const added = await attempt("Couldn't add the difference", async () => {
      await onAdd({ payeeName: payeeName.trim() || undefined, categoryId: category.id || undefined });
      toast.success('Difference added', { description: 'It is unapproved, so you can review it in Transactions.' });
    });
    if (!added) setBusy(false);
  };

  return (
    <div className={styles.differenceForm}>
      <span>
        {difference > 0 ? 'Statement has' : 'Pennywise has'} <strong>{formatDecimal(Math.abs(difference))}</strong> more. Add it
        as its own transaction:
      </span>
      <input
        className={parts.cellInput}
        value={payeeName}
        placeholder="Payee, e.g. CRED"
        aria-label="Payee for the difference"
        onChange={(e) => setPayeeName(e.target.value)}
      />
      <div className={styles.categoryField}>
        <CategoryDropdown
          variant="form"
          value={category.name}
          placeholder="Category"
          onClick={(id, name) => setCategory({ id, name })}
        />
      </div>
      <Button
        variant="secondary"
        disabled={busy || !payeeName.trim()}
        title={payeeName.trim() ? undefined : 'Name a payee first'}
        onClick={() => void add()}
      >
        {busy ? <CircleNotch size={16} className={parts.spin} /> : <Plus size={16} />}
        Add {signedText(difference)}
      </Button>
    </div>
  );
}

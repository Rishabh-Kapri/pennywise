import { useState } from 'react';
import { useAppDispatch } from '@/app/hooks';
import { Button } from '@/components/common';
import { fetchAllBudgets } from '@/features/budget/store/budgetSlice';
import { errorMessage, toast } from '@/utils';
import { leaveBudget } from '../api';
import styles from './Sharing.module.css';

/** Lets a member leave, after asking once more. */
export function LeaveBudget({ id, name }: { id?: string; name?: string }) {
  const dispatch = useAppDispatch();
  const [confirmLeave, setConfirmLeave] = useState(false);
  const [leaving, setLeaving] = useState(false);

  const leave = async () => {
    if (!id) return;
    setLeaving(true);
    try {
      await leaveBudget(id);
      toast.success('You left the budget', { description: name });
      // The list no longer has it, so the slice opens another one.
      await dispatch(fetchAllBudgets());
    } catch (err) {
      toast.error("Couldn't leave the budget", { description: errorMessage(err, 'Try again.') });
      setLeaving(false);
      setConfirmLeave(false);
    }
  };

  return (
    <div className={styles.form}>
      {confirmLeave ? (
        <>
          <Button variant="ghost" size="sm" disabled={leaving} onClick={() => setConfirmLeave(false)}>
            Stay
          </Button>
          <Button variant="dangerGhost" size="sm" disabled={leaving} onClick={leave}>
            {leaving ? 'Leaving…' : `Leave ${name ?? 'budget'}`}
          </Button>
          <span className={styles.muted}>You'd need a new invite to come back.</span>
        </>
      ) : (
        <Button variant="dangerGhost" size="sm" onClick={() => setConfirmLeave(true)}>
          Leave this budget
        </Button>
      )}
    </div>
  );
}

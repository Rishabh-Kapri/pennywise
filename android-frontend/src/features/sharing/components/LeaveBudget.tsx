import { useAppDispatch } from '../../../app/hooks';
import { layout } from '../../../components/layout';
import { Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { fetchAllBudgets } from '../../budget/store/budgetSlice';
import { leaveBudget } from '../api';
import { confirmDestructive } from '../../../utils/confirm';
import { useAlertedAction } from '../../../utils/useAlertedAction';
import type { Budget } from '../../budget/types';
import { describeFailure } from '../hooks/useSharing';

/** What a member who isn't the owner sees instead of the invite form. */
export function LeaveBudget({ budget, ownerName }: { budget: Budget | null; ownerName?: string }) {
  const dispatch = useAppDispatch();
  const { busy: leaving, run } = useAlertedAction(describeFailure);

  const leave = () => {
    if (!budget?.id) return;
    const budgetId = budget.id;
    confirmDestructive(
      `Leave ${budget.name}?`,
      "You'd need a new invite to come back.",
      'Leave',
      () =>
        void run(async () => {
          await leaveBudget(budgetId);
          // The list no longer has it, so the slice selects another one.
          await dispatch(fetchAllBudgets());
        }, "Couldn't leave the budget"),
      'Stay'
    );
  };

  return (
    <Card style={layout.gapMd}>
      <Caption>Only {ownerName || 'the owner'} can invite people or change who can do what.</Caption>
      <Button variant="danger" size="sm" disabled={leaving} onPress={leave}>
        {leaving ? 'Leaving…' : 'Leave this budget'}
      </Button>
    </Card>
  );
}

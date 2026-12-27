import { useAppSelector } from '../../app/hooks';
import { canWrite } from './types';

/** A missing role on an existing budget means owner. No selected budget grants no access. */
export function useCanEdit(): boolean {
  return useAppSelector(({ budgets: { selectedBudget } }) => !!selectedBudget && canWrite(selectedBudget.role));
}

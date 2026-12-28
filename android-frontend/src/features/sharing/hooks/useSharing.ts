import { useCallback, useEffect, useState } from 'react';
import { Alert } from 'react-native';
import { useAppDispatch } from '../../../app/hooks';
import { errorMessage } from '../../../utils/errors';
import { useAlertedAction } from '../../../utils/useAlertedAction';
import { fetchAllBudgets, setSelectedBudget, updateBudgetSelection } from '../../budget/store/budgetSlice';
import {
  acceptInvite,
  declineInvite,
  listBudgetInvites,
  listMembers,
  listMyInvites,
  revokeInvite
} from '../api';
import type { BudgetInvite, BudgetMember } from '../types';

/** What an alert says about a failed sharing action. */
export const describeFailure = (err: unknown) => errorMessage(err, 'Try again.');

/** Who is in the budget, the invites it sent, the invites sent to you, and answering or cancelling one. */
export function useSharing(budgetId: string | undefined, owner: boolean) {
  const dispatch = useAppDispatch();
  const { run } = useAlertedAction(describeFailure);
  const [members, setMembers] = useState<BudgetMember[] | null>(null);
  const [invites, setInvites] = useState<BudgetInvite[]>([]);
  const [myInvites, setMyInvites] = useState<BudgetInvite[]>([]);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [busyInvite, setBusyInvite] = useState<string | null>(null);

  const reload = useCallback(async () => {
    if (!budgetId) return;
    // Invites to you are a side list; a failed load shouldn't hide the members.
    void listMyInvites()
      .then((list) => setMyInvites(list ?? []))
      .catch(() => setMyInvites([]));
    try {
      const [loadedMembers, loadedInvites] = await Promise.all([
        listMembers(),
        owner ? listBudgetInvites() : Promise.resolve([] as BudgetInvite[])
      ]);
      setMembers(loadedMembers ?? []);
      setInvites(loadedInvites ?? []);
      setLoadError(null);
    } catch (err) {
      setLoadError(errorMessage(err, "Couldn't load who's in this budget."));
    }
  }, [budgetId, owner]);

  useEffect(() => {
    setMembers(null);
    void reload();
  }, [reload]);

  const actOn = async (invite: BudgetInvite, action: () => Promise<unknown>, failTitle: string) => {
    setBusyInvite(invite.id);
    const ok = await run(action, failTitle);
    setBusyInvite(null);
    return ok;
  };

  const dropMyInvite = (invite: BudgetInvite) =>
    setMyInvites((current) => current.filter((item) => item.id !== invite.id));

  const accept = async (invite: BudgetInvite) => {
    const join = async () => {
      const accepted = await acceptInvite(invite.id);
      dropMyInvite(invite);
      const budgets = await dispatch(fetchAllBudgets()).unwrap();
      const joined = budgets.find((item) => item.id === accepted.budgetId);
      if (joined) {
        dispatch(setSelectedBudget(joined));
        void dispatch(updateBudgetSelection({ budget: joined, isSelected: true }));
      }
      Alert.alert('Joined the budget', invite.budgetName ?? 'It is now your selected budget.');
    };
    if (!(await actOn(invite, join, "Couldn't join the budget"))) void reload();
  };

  const decline = async (invite: BudgetInvite) => {
    const refuse = async () => {
      await declineInvite(invite.id);
      dropMyInvite(invite);
    };
    if (!(await actOn(invite, refuse, "Couldn't decline the invite"))) void reload();
  };

  const revoke = async (invite: BudgetInvite) => {
    await actOn(invite, () => revokeInvite(invite.id), "Couldn't cancel the invite");
    void reload();
  };

  return { members, invites, myInvites, loadError, busyInvite, reload, accept, decline, revoke };
}

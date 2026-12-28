import { useState } from 'react';
import { useAppDispatch } from '@/app/hooks';
import { errorMessage, toast } from '@/utils';
import {
  createPayee,
  deletePayeeRule,
  deletePayees,
  mergePayees,
  type PayeeRuleInput,
  renamePayee,
  savePayeeRule,
} from '../store/payeeSlice';
import type { Payee, PayeeRule } from '../types/payee.types';

const plural = (count: number, noun: string) => `${count} ${noun}${count === 1 ? '' : 's'}`;

/** What can be done to payees and their rules. Each says how it went; `saving` is true meanwhile. */
export function usePayeeActions() {
  const dispatch = useAppDispatch();
  const [saving, setSaving] = useState(false);

  /** The task's result, or undefined once its failure has been shown. */
  const run = async <T>(task: () => Promise<T>, failTitle: string): Promise<T | undefined> => {
    setSaving(true);
    try {
      return await task();
    } catch (err) {
      toast.error(failTitle, { description: errorMessage(err, 'Please try again.') });
      return undefined;
    } finally {
      setSaving(false);
    }
  };

  /** Whether a task that returns nothing worked. */
  const succeeded = async (task: () => Promise<unknown>, failTitle: string) =>
    Boolean(await run(async () => {
      await task();
      return true;
    }, failTitle));

  const create = async (name: string) => {
    const created = await run(() => dispatch(createPayee(name)).unwrap(), "Couldn't add payee");
    if (created) toast.success('Payee added', { description: 'Add a rule so bank emails find it.' });
    return created;
  };

  const rename = async (id: string, name: string) => {
    const done = await succeeded(() => dispatch(renamePayee({ id, name })).unwrap(), "Couldn't rename payee");
    if (done) toast.success('Payee renamed');
    return done;
  };

  const saveRule = async (input: PayeeRuleInput) => {
    const done = await succeeded(() => dispatch(savePayeeRule(input)).unwrap(), "Couldn't save rule");
    if (done) {
      const moved = input.originalPayeeId && input.originalPayeeId !== input.payeeId;
      toast.success(input.ruleId ? (moved ? 'Rule moved' : 'Rule updated') : 'Rule added');
    }
    return done;
  };

  const removeRule = async (rule: PayeeRule) => {
    const done = await succeeded(
      () => dispatch(deletePayeeRule({ payeeId: rule.payeeId, ruleId: rule.id })).unwrap(),
      "Couldn't delete rule",
    );
    if (done) toast.success('Rule deleted');
    return done;
  };

  const merge = async (target: Payee | undefined, targetId: string, sourceIds: string[], name: string) => {
    const result = await run(() => dispatch(mergePayees({ targetId, sourceIds })).unwrap(), "Couldn't merge payees");
    if (!result) return false;
    // The merge has happened even if the rename then fails, so they fail apart.
    if (target && name && name !== target.name) {
      await run(() => dispatch(renamePayee({ id: targetId, name })).unwrap(), "Merged, but couldn't rename the payee");
    }
    toast.success(`Merged ${result.mergedPayees + 1} payees`, {
      description: `${plural(result.transactions, 'transaction')} and ${plural(result.rules, 'rule')} moved to ${name || target?.name}.`,
    });
    return true;
  };

  /** The ids that couldn't be deleted, or undefined when the whole request failed. */
  const remove = async (ids: string[]) => {
    const failed = await run(() => dispatch(deletePayees(ids)).unwrap(), "Couldn't delete payees");
    if (!failed) return undefined;
    const deleted = ids.length - failed.length;
    if (failed.length === 0) toast.success(deleted === 1 ? 'Payee deleted' : `${deleted} payees deleted`);
    else toast.error(`Deleted ${deleted} of ${ids.length} payees`, { description: 'The rest are still selected; try again.' });
    return failed;
  };

  return { saving, create, rename, saveRule, removeRule, merge, remove };
}

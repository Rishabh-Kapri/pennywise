import { Alert } from 'react-native';
import { useAppDispatch } from '../../app/hooks';
import { confirmDestructive } from '../../utils/confirm';
import {
  deletePayeeRule,
  deletePayees,
  mergePayees,
  renamePayee,
  savePayeeRule,
  type PayeeRuleInput
} from './store/payeeSlice';
import type { Payee, PayeeRule } from './types';
import { errorMessage } from '../../utils/errors';
import { useAlertedAction } from '../../utils/useAlertedAction';

/** A rejected thunk gives a plain object, so its reason needs errorMessage. */
const describeFailure = (err: unknown) => errorMessage(err, 'Please try again.');

/** What can be done to one payee. `onGone` runs once it has been deleted or merged away. */
export function usePayeeActions(payee: Payee, transactionCount: number, ruleCount: number, onGone: () => void) {
  const dispatch = useAppDispatch();
  const { busy: saving, run } = useAlertedAction(describeFailure);
  const payeeId = payee.id as string;

  const rename = (name: string) => run(() => dispatch(renamePayee({ id: payeeId, name })).unwrap(), "Couldn't rename");

  const saveRule = (input: PayeeRuleInput) => run(() => dispatch(savePayeeRule(input)).unwrap(), "Couldn't save rule");

  const confirmDelete = () =>
    confirmDestructive(
      `Delete ${payee.name}?`,
      transactionCount
        ? `${transactionCount} transactions keep their history but lose this payee. Merging into another payee is usually better.`
        : 'This payee has no transactions.',
      'Delete',
      () =>
        void run(async () => {
          const failed = await dispatch(deletePayees([payeeId])).unwrap();
          if (failed.length) throw new Error('The server refused the delete.');
          onGone();
        }, "Couldn't delete payee")
    );

  const confirmMerge = (target: Payee) =>
    Alert.alert(
      `Merge into ${target.name}?`,
      `${payee.name}'s ${transactionCount} transactions and ${ruleCount} rules move to ${target.name}, and ${payee.name} is removed.`,
      [
        { text: 'Cancel', style: 'cancel' },
        {
          text: 'Merge',
          onPress: () =>
            void run(async () => {
              await dispatch(mergePayees({ targetId: target.id as string, sourceIds: [payeeId] })).unwrap();
              onGone();
            }, "Couldn't merge")
        }
      ]
    );

  const confirmDeleteRule = (rule: PayeeRule) =>
    confirmDestructive('Delete rule?', `“${rule.matchString}” will stop matching ${payee.name}.`, 'Delete', () =>
      void run(
        () => dispatch(deletePayeeRule({ payeeId: rule.payeeId, ruleId: rule.id })).unwrap(),
        "Couldn't delete rule"
      )
    );

  return { saving, rename, saveRule, confirmDelete, confirmMerge, confirmDeleteRule };
}

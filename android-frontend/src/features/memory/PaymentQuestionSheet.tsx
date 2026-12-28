import { useEffect, useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { useAppSelector } from '../../app/hooks';
import { AppText } from '../../components/AppText';
import { Button } from '../../components/Button';
import { ErrorNote } from '../../components/Form';
import { Sheet } from '../../components/Sheet';
import { spacing } from '../../theme';
import { apiClient } from '../../utils/api';
import { errorMessage } from '../../utils/errors';
import { useCanEdit } from '../sharing/useCanEdit';
import { APPLIES, questionPath, questionText, type Applies } from './learned';
import { setQuestion, useQuestion, type Asked } from './paymentQuestion';

function Question({ asked }: { asked: Asked }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const answer = async (applies: Applies) => {
    setBusy(true);
    setError('');
    try {
      await apiClient.put(questionPath(asked.transactionId), { applies });
      setQuestion(null);
    } catch (err) {
      setError(errorMessage(err, "Couldn't save your answer. Try again."));
      setBusy(false);
    }
  };

  return (
    <Sheet visible title="What about the next one?" onClose={() => setQuestion(null)}>
      <View style={styles.body}>
        <AppText>{questionText(asked)}</AppText>
        {error ? <ErrorNote>{error}</ErrorNote> : null}
        <View style={styles.answers}>
          {APPLIES.map(({ value, label }) => (
            <Button key={value} variant="secondary" size="sm" disabled={busy} onPress={() => void answer(value)}>
              {label}
            </Button>
          ))}
        </View>
      </View>
    </Sheet>
  );
}

/** Closing it without an answer leaves the payee unsettled. */
export function PaymentQuestionSheet() {
  const asked = useQuestion();
  const budgetId = useAppSelector((state) => state.budgets.selectedBudget?.id);
  const canEdit = useCanEdit();
  // The question lives outside React. Drop it with the budget visit.
  useEffect(() => () => setQuestion(null), []);
  if (!canEdit || !asked || asked.budgetId !== budgetId) return null;
  return <Question key={asked.transactionId} asked={asked} />;
}

const styles = StyleSheet.create({
  body: { gap: spacing.lg, paddingBottom: spacing.md },
  answers: { flexDirection: 'row', flexWrap: 'wrap', gap: spacing.sm }
});

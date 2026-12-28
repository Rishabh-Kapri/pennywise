import { useState } from 'react';
import { XIcon } from '@phosphor-icons/react';
import { useAppSelector } from '@/app/hooks';
import { Button } from '@/components/common';
import { selectSelectedBudget } from '@/features/budget/store/budgetSlice';
import { apiClient, errorMessage, toast } from '@/utils';
import { answeredText, APPLIES, questionPath, questionText, type Applies } from './learned';
import { setQuestion, useQuestion, type Asked } from './paymentQuestion';
import styles from './PaymentQuestionCard.module.css';

function Card({ asked }: { asked: Asked }) {
  const [busy, setBusy] = useState(false);

  const answer = async (applies: Applies) => {
    setBusy(true);
    try {
      await apiClient.put(questionPath(asked.transactionId), { applies });
      setQuestion(null);
      toast.success('Got it', { description: answeredText(asked, applies) });
    } catch (err) {
      setBusy(false);
      toast.error("Couldn't save your answer", { description: errorMessage(err, 'Please try again.') });
    }
  };

  return (
    <section className={styles.card} aria-label="What about next time?" aria-live="polite">
      <div className={styles.text}>
        <p>{questionText(asked)}</p>
        <p className={styles.muted}>What about the next one?</p>
      </div>
      <Button variant="ghost" size="sm" iconOnly className={styles.close} aria-label="Not now" onClick={() => setQuestion(null)}>
        <XIcon size={16} />
      </Button>
      <div className={styles.answers}>
        {APPLIES.map(({ value, label }) => (
          <Button key={value} variant="secondary" size="sm" disabled={busy} onClick={() => void answer(value)}>
            {label}
          </Button>
        ))}
      </div>
    </section>
  );
}

/** Stays until it's answered or closed: closing leaves the payee unsettled. */
export default function PaymentQuestionCard() {
  const asked = useQuestion();
  const budgetId = useAppSelector(selectSelectedBudget)?.id;
  if (!asked || asked.budgetId !== budgetId) return null;
  return <Card key={asked.transactionId} asked={asked} />;
}

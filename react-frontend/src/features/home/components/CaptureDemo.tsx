import { useState, type ReactNode } from 'react';
import { formatCurrency } from '@/utils/format';
import demo from './DemoPanel.module.css';
import styles from './CaptureDemo.module.css';

/** The message pipeline's steps, in order; `from` is the step that finds each detail. */
const STEPS = [
  { name: 'Check', note: 'Is this a payment at all? Offers and login alerts stop here.' },
  { name: 'Extract', note: 'The amount, the shop and the date are read out of the email.' },
  { name: 'Verify', note: 'Every detail is compared with the email again before it’s trusted.' },
  { name: 'Look up', note: 'You’ve paid Corner Bistro before, so its category is already known.' },
  { name: 'Create', note: 'The transaction is added once. The same email can’t add it twice.' },
];
const FIELDS: { label: string; value: string; from: number }[] = [
  { label: 'Kind', value: 'Payment', from: 0 },
  { label: 'Amount', value: formatCurrency(842), from: 1 },
  { label: 'Payee', value: 'Corner Bistro', from: 1 },
  { label: 'Date', value: '23 Dec, 7:41 pm', from: 1 },
  { label: 'Account', value: 'Everyday Bank', from: 2 },
  { label: 'Category', value: 'Dining Out', from: 3 },
];

export function CaptureDemo() {
  const [step, setStep] = useState(STEPS.length - 1);
  const found = (from: number, text: ReactNode) => <mark data-on={step >= from || undefined}>{text}</mark>;
  return (
    <div className={demo.panel}>
      <ol className={styles.steps} aria-label="How an email becomes a transaction">
        {STEPS.map(({ name }, i) => (
          <li key={name}>
            <button type="button" aria-pressed={step === i} data-done={i <= step || undefined} onClick={() => setStep(i)}>
              <span>{i + 1}</span> {name}
            </button>
          </li>
        ))}
      </ol>
      <p className={styles.note} aria-live="polite">
        {STEPS[step].note}
      </p>
      <div className={styles.split}>
        <div className={styles.email}>
          <p className={styles.from}>
            Everyday Bank <span>7:41 pm</span>
          </p>
          <p>
            Dear customer, {found(1, 'INR 842.00')} was debited from your {found(2, 'account ending 4523')} for a payment to{' '}
            {found(1, 'CORNER BISTRO')} on {found(1, '23-12-26')}. If this wasn’t you, call your bank immediately.
          </p>
        </div>
        <div>
          <dl className={demo.fields}>
            {FIELDS.map(({ label, value, from }) => (
              <div key={label} data-on={step >= from || undefined}>
                <dt>{label}</dt>
                <dd>{step >= from ? value : 'Not known yet'}</dd>
              </div>
            ))}
          </dl>
          <p className={styles.result} data-on={step === STEPS.length - 1 || undefined}>
            {step === STEPS.length - 1 ? 'Added to your budget' : 'Not added yet'}
          </p>
        </div>
      </div>
    </div>
  );
}

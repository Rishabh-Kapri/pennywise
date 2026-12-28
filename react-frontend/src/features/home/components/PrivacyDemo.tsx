import { useState } from 'react';
import { formatCurrency, formatSignedCurrency } from '@/utils/format';
import demo from './DemoPanel.module.css';
import styles from './PrivacyDemo.module.css';

/** The assistant's four settings, in the words of Settings → AI, and what each lets a model have. */
const MODES: { name: string; note: string; sees: [label: string, value: string][] }[] = [
  {
    name: 'Exact amounts',
    note: 'Everything it needs to answer, with your account and phone numbers swapped out.',
    sees: [
      ['Dining Out, December', formatCurrency(7327)],
      ['Corner Bistro, 23 Dec', formatSignedCurrency(-842)],
      ['Paid from', '[account 1 ending 4523]'],
    ],
  },
  {
    name: 'Totals only',
    note: 'Sums that Pennywise works out itself. Single transactions stay with you.',
    sees: [
      ['Dining Out, December', formatCurrency(7327)],
      ['Single transactions', 'Not sent'],
      ['Account balances', 'Not sent'],
    ],
  },
  {
    name: 'No amounts',
    note: 'It can still tell you where to look, but not how much.',
    sees: [
      ['Dining Out, December', 'Amount not sent'],
      ['Corner Bistro, 23 Dec', 'Amount not sent'],
      ['Paid from', '[account 1 ending 4523]'],
    ],
  },
  {
    name: 'Don’t use',
    note: 'This model isn’t asked. The next one on your list answers instead.',
    sees: [
      ['Dining Out, December', 'Not sent'],
      ['Corner Bistro, 23 Dec', 'Not sent'],
      ['Paid from', 'Not sent'],
    ],
  },
];

export function PrivacyDemo() {
  const [mode, setMode] = useState(1);
  const { note, sees } = MODES[mode];
  return (
    <div className={`${demo.panel} ${demo.ask}`}>
      <div className={demo.questions}>
        <p>Your chats with Penny</p>
        {MODES.map(({ name }, i) => (
          <button key={name} type="button" aria-pressed={mode === i} onClick={() => setMode(i)}>
            {name}
          </button>
        ))}
      </div>
      <div className={styles.sees} aria-live="polite">
        <p>What the model is sent</p>
        <dl className={demo.fields}>
          {sees.map(([label, value]) => (
            <div key={label} data-on={!/not sent/i.test(value) || undefined}>
              <dt>{label}</dt>
              <dd>{value}</dd>
            </div>
          ))}
        </dl>
        <small>{note}</small>
      </div>
    </div>
  );
}

import { useState } from 'react';
import { ArrowUUpLeft, Bell, CreditCard, Receipt, type Icon } from '@phosphor-icons/react';
import { formatCurrency } from '@/utils/format';
import demo from './DemoPanel.module.css';
import styles from './WatchDemo.module.css';

const ITEMS: { icon: Icon; title: string; text: string; when: string; tone?: 'late' }[] = [
  { icon: CreditCard, title: 'Travel Card bill is due in 5 days', text: `${formatCurrency(14200)} left to pay.`, when: '28 Dec' },
  { icon: Receipt, title: 'Car insurance is due in 7 days', text: `${formatCurrency(21800)} to pay.`, when: '30 Dec' },
  { icon: Bell, title: 'Wavelink debit not seen', text: `${formatCurrency(999)} was due on 20 Dec.`, when: '3 days late', tone: 'late' },
];

export function WatchDemo() {
  const [answer, setAnswer] = useState<'yes' | 'no'>();
  return (
    <div className={demo.panel}>
      <ul className={styles.watch}>
        <li>
          <ArrowUUpLeft size={20} aria-hidden />
          <div aria-live="polite">
            <p>{answer === 'yes' ? 'Refund from Northwind Store received' : answer === 'no' ? 'Still waiting on Northwind Store' : 'Refund from Northwind Store may be here'}</p>
            <small>
              {answer === 'yes'
                ? `${formatCurrency(2499)} went back into Shopping.`
                : answer === 'no'
                  ? 'You won’t be asked about that payment again.'
                  : `${formatCurrency(2499)} came in on 22 Dec. Is this it?`}
            </small>
          </div>
          {answer ? (
            <button type="button" className={demo.choice} onClick={() => setAnswer(undefined)}>
              Undo
            </button>
          ) : (
            <span className={styles.choices}>
              <button type="button" className={demo.choice} data-main onClick={() => setAnswer('yes')}>
                This is it
              </button>
              <button type="button" className={demo.choice} onClick={() => setAnswer('no')}>
                Not this one
              </button>
            </span>
          )}
        </li>
        {ITEMS.map(({ icon: ItemIcon, title, text, when, tone }) => (
          <li key={title}>
            <ItemIcon size={20} aria-hidden />
            <div>
              <p>{title}</p>
              <small>{text}</small>
            </div>
            <span className={styles.when} data-tone={tone}>
              {when}
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}

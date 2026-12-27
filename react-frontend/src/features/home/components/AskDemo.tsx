import { useState } from 'react';
import { Sparkle } from '@phosphor-icons/react';
import { formatCurrency } from '@/utils/format';
import demo from './DemoPanel.module.css';
import styles from './AskDemo.module.css';

const CHATS: { question: string; looked: [string, string][]; answer: string; more: string }[] = [
  {
    question: 'Can I afford a weekend trip this month?',
    looked: [
      ['Summarized spending', 'Grouped by category across 13 groups'],
      ['Queried data', 'Returned 16 rows'],
    ],
    answer: `Yes, up to ${formatCurrency(48000)}.`,
    more: 'That’s what you’ve set aside in Vacation, so nothing else has to give. Wait until after the 1st to pay, though. Everyday Bank runs low before your salary arrives.',
  },
  {
    question: 'What did I spend most on in December?',
    looked: [['Summarized spending', 'Grouped by category across 13 groups']],
    answer: `Rent, at ${formatCurrency(25344)}.`,
    more: `Groceries come next at ${formatCurrency(11475)}, then Shopping at ${formatCurrency(7986)} after your refund. Together they’re about two thirds of the ${formatCurrency(68605)} you’ve spent.`,
  },
  {
    question: 'Am I eating out more than last month?',
    looked: [
      ['Loaded budget context', '16 categories'],
      ['Summarized spending', 'Grouped by category across 2 groups'],
    ],
    answer: `Yes, by ${formatCurrency(507)} so far.`,
    more: `Dining Out is at ${formatCurrency(7327)}, against ${formatCurrency(6820)} for all of November. You still have ${formatCurrency(173)} of this month’s ${formatCurrency(7500)} left.`,
  },
];

export function AskDemo() {
  const [open, setOpen] = useState(0);
  const chat = CHATS[open];
  return (
    <div className={`${demo.panel} ${demo.ask}`}>
      <div className={demo.questions}>
        <p>Try one</p>
        {CHATS.map(({ question }, i) => (
          <button key={question} type="button" aria-pressed={open === i} onClick={() => setOpen(i)}>
            {question}
          </button>
        ))}
        <small>Sample budget, prepared answers</small>
      </div>
      <div className={styles.chat} aria-live="polite">
        <p className={styles.mine}>{chat.question}</p>
        <div key={open} className={styles.penny}>
          {chat.looked.map(([did, what]) => (
            <p key={did} className={styles.looked}>
              <Sparkle size={16} weight="fill" aria-hidden />
              <span>
                {did} <small>{what}</small>
              </span>
            </p>
          ))}
          <p className={styles.answer}>
            <strong>{chat.answer}</strong> {chat.more}
          </p>
        </div>
      </div>
    </div>
  );
}

import { formatCurrency, formatSignedCurrency } from '@/utils/format';
import { Scene, Typed } from './Scene';
import table from './SceneTable.module.css';
import styles from './HeroScene.module.css';
import { useTicks } from './useTicks';

const ROWS: [payee: string, category: string, account: string, amount: number][] = [
  ['Fresh Basket', 'Groceries', 'Everyday Bank', -1240],
  ['Northwind Store', 'Shopping', 'Everyday Bank', 2499],
  ['Corner Bistro', 'Dining Out', 'Everyday Bank', -842],
  ['Metro Card', 'Transport', 'Travel Card', -500],
  ['Wavelink', 'Internet', 'Travel Card', -999],
];
/** The row that arrives while you watch. */
const NEW = 2;
const ANSWER = `Yes, up to ${formatCurrency(48000)} from Vacation.`;

/** When each part starts, in ticks; typing adds a character a tick. */
const ARRIVES = 22, FILES = 42, ANSWERS = 66, END = ANSWERS + ANSWER.length + 26;

/** The home page's scene: Cipher files a payment, then Penny answers a question. */
export function HeroScene() {
  const tick = useTicks(END);
  return (
    <Scene>
      <p className={styles.title}>
        December <span>{formatCurrency(3400)} ready to assign</span>
      </p>
      <div className={table.table}>
        <div className={table.head}>
          <span>Payee</span>
          <span>Category</span>
          <span>Account</span>
          <span>Amount</span>
        </div>
        {ROWS.map(([payee, category, account, amount], i) => (
          <div key={payee} className={table.row} data-new={i === NEW || undefined} data-in={i !== NEW || tick >= ARRIVES || undefined}>
            <div>
              <span>{payee}</span>
              <span>{i === NEW ? <Typed text={category} count={tick - FILES} by="Cipher" /> : category}</span>
              <span>{account}</span>
              <span>{formatSignedCurrency(amount, true)}</span>
            </div>
          </div>
        ))}
      </div>
      <div className={styles.chat}>
        <p>Can I afford a weekend trip this month?</p>
        <p>
          <Typed text={ANSWER} count={tick - ANSWERS} by="Penny" />
        </p>
      </div>
    </Scene>
  );
}

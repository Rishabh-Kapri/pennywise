import { Sparkle } from '@phosphor-icons/react';
import { formatCurrency, formatSignedCurrency } from '@/utils/format';
import { Scene, Typed } from './Scene';
import table from './SceneTable.module.css';
import styles from './FeatureScenes.module.css';
import { useTicks } from './useTicks';

/** One scene per feature page. `tick` thresholds are when each part happens. */

export function CaptureScene() {
  const tick = useTicks(90);
  const mark = (at: number, text: string) => <mark data-on={tick >= at || undefined}>{text}</mark>;
  const fields: [label: string, value: string, at: number][] = [
    ['Amount', formatCurrency(842), 22],
    ['Payee', 'Corner Bistro', 34],
    ['Date', '23 December', 46],
  ];
  return (
    <Scene>
      <div className={styles.letter}>
        <p className={styles.from}>
          Everyday Bank <span>7:41 pm</span>
        </p>
        <p>
          Dear customer, {mark(20, 'INR 842.00')} was debited from your account ending 4523 for a payment to {mark(32, 'CORNER BISTRO')} on{' '}
          {mark(44, '23-12-26')}. If this wasn’t you, call your bank immediately.
        </p>
      </div>
      <div className={styles.fields}>
        {fields.map(([label, value, at]) => (
          <p key={label} data-on={tick >= at || undefined}>
            <span>{label}</span>
            <span>{value}</span>
          </p>
        ))}
        <p data-on>
          <span>Category</span>
          <Typed text="Dining Out" count={tick - 62} by="Cipher" />
        </p>
      </div>
    </Scene>
  );
}

export function PennyScene() {
  const answer = `${formatCurrency(507)} more than November, so far.`;
  const tick = useTicks(70 + answer.length + 10);
  const steps: [did: string, what: string, at: number][] = [
    ['Loaded budget context', '16 categories', 22],
    ['Summarized spending', 'Grouped by category', 42],
  ];
  return (
    <Scene>
      <div className={styles.talk}>
        <p className={styles.question}>Am I eating out more than last month?</p>
        {steps.map(([did, what, at]) => (
          <p key={did} className={styles.step} data-on={tick >= at || undefined}>
            <Sparkle size={30} weight="fill" />
            <span>{did}</span>
            <small>{what}</small>
          </p>
        ))}
        <p className={styles.reply}>
          <Typed text={answer} count={tick - 66} by="Penny" />
        </p>
      </div>
    </Scene>
  );
}

export function FollowUpScene() {
  const tick = useTicks(70);
  const received = tick >= 58;
  const rows: [what: string, detail: string, when: string][] = [
    ['Car insurance', `${formatCurrency(21800)} to pay`, '30 Dec'],
    ['Travel Card bill', `${formatCurrency(14200)} left to pay`, '28 Dec'],
    ['Refund, Northwind Store', received ? 'Received' : `${formatCurrency(2499)} may be here`, '22 Dec'],
    ['Wavelink', 'Debit not seen', '20 Dec'],
    ['Lent to Asha', `${formatCurrency(1500)} of ${formatCurrency(4000)} back`, '15 Dec'],
  ];
  return (
    <Scene>
      <div className={table.table} data-kind="watch">
        {rows.map(([what, detail, when], i) => (
          <div key={what} className={table.row} data-in data-new={i === 2 || undefined}>
            <div>
              <span>{what}</span>
              <span className={i === 2 ? table.status : undefined} data-on={(i === 2 && tick >= 26) || undefined}>
                {detail}
              </span>
              <span>{when}</span>
            </div>
          </div>
        ))}
      </div>
    </Scene>
  );
}

export function PlanningScene() {
  const tick = useTicks(80);
  return (
    <Scene>
      <div className={styles.forecast}>
        <p className={styles.from}>
          Everyday Bank <span>Next three weeks</span>
        </p>
        <svg viewBox="0 0 1400 465">
          {[110, 230].map((y) => (
            <path key={y} d={`M0 ${y}H1400`} className={styles.grid} />
          ))}
          <path d="M0 350H1400" className={styles.zero} />
          <path d="M0 236H380V290H560V384H740V60H820V132H900V200H1400" pathLength={1} className={styles.line} data-drawn={tick >= 6 || undefined} />
          <circle cx="650" cy="384" r="11" data-on={tick >= 44 || undefined} />
          <text x="570" y="444" data-on={tick >= 46 || undefined}>
            {formatSignedCurrency(-4095)} on 30 Dec
          </text>
          <text x="926" y="92" className={styles.soft} data-on={tick >= 60 || undefined}>
            +{formatCurrency(120000)} salary
          </text>
        </svg>
      </div>
    </Scene>
  );
}

export function PrivacyScene() {
  const tick = useTicks(80);
  const swap = (at: number, real: string, alias: string) => (
    <span className={styles.swap} data-on={tick >= at || undefined}>
      <span>{real}</span>
      <span>{alias}</span>
    </span>
  );
  return (
    <Scene>
      <div className={styles.letter} data-wide>
        <p className={styles.from}>
          What the model sees <span>Everyday Bank</span>
        </p>
        <p>Your account {swap(24, '50100000004523', '[account 1 ending 4523]')}</p>
        <p>was debited {formatCurrency(842)} at Corner Bistro.</p>
        <p>The code is {swap(40, '481 920', '[removed]')}</p>
        <p>Not you? Call {swap(56, '98200 00000', '[phone 1]')}</p>
      </div>
    </Scene>
  );
}

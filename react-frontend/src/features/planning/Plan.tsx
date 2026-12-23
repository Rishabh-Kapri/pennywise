import { useSearchParams } from 'react-router-dom';
import { SyncNotice } from '@/features/mail/SyncNotice';
import { ForecastTab } from './ForecastTab';
import { GoalsTab } from './GoalsTab';
import { HealthTab } from './HealthTab';
import { MonthTab } from './MonthTab';
import { ScenariosTab } from './ScenariosTab';
import styles from './Plan.module.css';

const TABS = [
  { key: 'forecast', label: 'Forecast', about: 'Where your balances are heading', view: ForecastTab },
  { key: 'goals', label: 'Goals', about: 'What you’re saving for, and how close it is', view: GoalsTab },
  { key: 'health', label: 'Health', about: 'How your finances are doing', view: HealthTab },
  { key: 'month', label: 'Month review', about: 'What a month was meant to cost, and what it did', view: MonthTab },
  { key: 'whatif', label: 'What if', about: 'Try a decision out. Your budget stays as it is', view: ScenariosTab },
];

/** Looking ahead and back: everything here is a view, and nothing changes the budget without a click. */
export default function Plan() {
  const [params, setParams] = useSearchParams();
  const tab = TABS.find((t) => t.key === params.get('tab')) ?? TABS[0];
  const View = tab.view;
  return (
    <div className={styles.container}>
      <div className={styles.inner}>
        <header>
          <h1 className={styles.title}>Plan</h1>
          <p className={styles.subtitle}>{tab.about}</p>
        </header>
        <nav className={styles.tabs} aria-label="Plan">
          {TABS.map((t) => (
            <button
              key={t.key}
              type="button"
              className={styles.tab}
              aria-current={t === tab ? 'page' : undefined}
              onClick={() => setParams({ tab: t.key }, { replace: true })}
            >
              {t.label}
            </button>
          ))}
        </nav>
        <SyncNotice />
        <View key={tab.key} />
      </div>
    </div>
  );
}

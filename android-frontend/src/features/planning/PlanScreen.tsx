import { useState } from 'react';
import { Screen } from '../../components/Screen';
import { StackHeader } from '../../components/StackHeader';
import { ChoiceChips } from '../../components/Form';
import { useRoute, type RouteProp } from '@react-navigation/native';
import type { RootStackParamList } from '../../navigation/types';
import { spacing } from '../../theme';
import { SyncNotice } from '../mail/SyncNotice';
import { ForecastTab } from './ForecastTab';
import { GoalsTab } from './GoalsTab';
import { HealthTab } from './HealthTab';
import { MonthTab } from './MonthTab';
import { ScenariosTab } from './ScenariosTab';

const VIEWS = { forecast: ForecastTab, goals: GoalsTab, health: HealthTab, month: MonthTab, whatif: ScenariosTab };
export type PlanTab = keyof typeof VIEWS;
const TABS: { value: PlanTab; label: string }[] = [
  { value: 'forecast', label: 'Forecast' },
  { value: 'goals', label: 'Goals' },
  { value: 'health', label: 'Health' },
  { value: 'month', label: 'Month review' },
  { value: 'whatif', label: 'What if' }
];

/** Looking ahead and back. Nothing here changes the budget without a tap. */
export function PlanScreen() {
  const { params } = useRoute<RouteProp<RootStackParamList, 'Plan'>>();
  const [tab, setTab] = useState<PlanTab>(params?.tab ?? TABS[0].value);
  const View = VIEWS[tab];
  return (
    <Screen style={{ gap: spacing.lg }}>
      <StackHeader title="Plan" />
      <ChoiceChips options={TABS} value={tab} onChange={setTab} />
      <SyncNotice />
      <View />
    </Screen>
  );
}

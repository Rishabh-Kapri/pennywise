import type { RootStackParamList } from '../../navigation/types';

/** The screen that settles a reminder. Push data can hold anything. */
const SCREENS: Record<string, 'Bills' | 'MoneyOwed' | 'Mail' | 'Plan'> = {
  bill: 'Bills',
  card: 'Bills',
  repeat: 'Bills',
  owed: 'MoneyOwed',
  sync: 'Mail',
  review: 'Plan'
};
export function openAlert(
  navigation: { navigate: (screen: 'Bills' | 'MoneyOwed' | 'Mail' | 'Alerts' | 'Plan', params?: RootStackParamList['Plan']) => void },
  kind: unknown
) {
  const screen = SCREENS[String(kind)] ?? 'Alerts';
  if (screen === 'Plan') navigation.navigate(screen, { tab: 'month' });
  else navigation.navigate(screen);
}

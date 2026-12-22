import type { Alert } from './useAlerts';

/** The screen that settles a reminder. Push data can hold anything. */
export function alertScreen(kind: Alert['kind'] | string | undefined): 'Bills' | 'MoneyOwed' | 'Mail' | 'Alerts' {
  if (kind === 'bill' || kind === 'card' || kind === 'repeat') return 'Bills';
  if (kind === 'owed') return 'MoneyOwed';
  return kind === 'sync' ? 'Mail' : 'Alerts';
}

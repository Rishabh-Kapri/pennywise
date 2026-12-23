/** Back sooner than this, the user is still in the middle of something. */
const RESTART_AFTER_MS = 5 * 60_000;

/** Whether a downloaded update may restart the app as the user comes back to it. */
export function mayRestart(now: { awayMs: number; screen: string | undefined; openForms: number }): boolean {
  // Main is the tabs. Every other screen could hold typing or be where a notification led.
  return now.awayMs >= RESTART_AFTER_MS && now.screen === 'Main' && now.openForms === 0;
}

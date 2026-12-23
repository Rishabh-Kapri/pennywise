import { useEffect } from 'react';
import { AppState } from 'react-native';
import * as Updates from 'expo-updates';
import { reloadApp } from './reloadApp';
import { mayRestart } from './updatePolicy';

const CHECK_EVERY_MS = 5 * 60_000;
/** Lets a tapped notification open its screen before deciding to restart. */
const SETTLE_MS = 1_000;

let openForms = 0;

/** Keeps an update from restarting the app while the calling sheet or editor is on screen. */
export function useHoldUpdates() {
  useEffect(() => {
    openForms += 1;
    return () => {
      openForms -= 1;
    };
  }, []);
}

/** True once an update (or a roll back to the APK's own bundle) is ready to start. */
async function download(): Promise<boolean> {
  const found = await Updates.checkForUpdateAsync();
  if (!found.isAvailable && !(found.isRollBackToEmbedded && !Updates.isEmbeddedLaunch)) return false;
  await Updates.fetchUpdateAsync();
  return true;
}

/**
 * Preview builds take updates by themselves: downloaded when the app opens or
 * comes back, used from the next start, or on coming back after a while with
 * nothing open. Done here because `updates.checkAutomatically` is native config.
 */
export function useAutoUpdate(currentScreen: () => string | undefined) {
  useEffect(() => {
    if (!Updates.isEnabled || Updates.channel !== 'preview') return;
    let ready = false;
    let busy = false;
    let checkedAt = 0;
    let leftAt: number | null = null;
    let settle: ReturnType<typeof setTimeout> | undefined;

    const check = async () => {
      if (ready || busy || Date.now() - checkedAt < CHECK_EVERY_MS) return;
      busy = true;
      try {
        ready = await download();
        checkedAt = Date.now();
      } catch (error) {
        // offline, most likely; the next return tries again
        console.log('[updates] check failed', error);
      } finally {
        busy = false;
      }
    };

    const subscription = AppState.addEventListener('change', (status) => {
      if (status === 'background') {
        leftAt = Date.now();
        clearTimeout(settle);
      } else if (status === 'active' && leftAt !== null) {
        const awayMs = Date.now() - leftAt;
        leftAt = null;
        if (!ready) {
          void check();
          return;
        }
        settle = setTimeout(() => {
          if (!mayRestart({ awayMs, screen: currentScreen(), openForms })) return;
          reloadApp().catch((error: unknown) => console.log('[updates] restart failed', error));
        }, SETTLE_MS);
      }
    });
    void check();
    return () => {
      clearTimeout(settle);
      subscription.remove();
    };
  }, [currentScreen]);
}

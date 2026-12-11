import { DevSettings } from 'react-native';
import * as Updates from 'expo-updates';

/** Restarts the JS bundle. The boot splash covers it; unsaved editor drafts are lost. */
export async function reloadApp(): Promise<void> {
  if (__DEV__) {
    DevSettings.reload();
    return;
  }
  await Updates.reloadAsync();
}

import { useCallback, useEffect, useState } from 'react';
import { Alert, Linking, StyleSheet, View } from 'react-native';
import * as Updates from 'expo-updates';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { colors, spacing } from '../../../theme';
import { fetchLatestApk, isExpired, isNewer, type LatestApk } from '../latestApk';

const EXPIRED = 'The download link has expired. Ask for a new build.';

/**
 * Checks for an OTA update now. Preview builds also take them on their own
 * (`utils/autoUpdate.ts`); on other channels this is the only way. Updates stop reaching an APK
 * once a newer one has other native code, so it also says when to install that.
 */
export function AppUpdates() {
  const [busy, setBusy] = useState(false);
  const [newApk, setNewApk] = useState<LatestApk | null>(null);

  const checkApk = useCallback(async () => {
    // Only preview builds are installed from an APK. The runtime version is the
    // installed APK's own version, whichever update is running.
    if (Updates.channel !== 'preview' || !Updates.runtimeVersion) return null;
    const apk = await fetchLatestApk();
    const found = apk && isNewer(apk.version, Updates.runtimeVersion) ? apk : null;
    setNewApk(found);
    return found;
  }, []);

  useEffect(() => {
    // Offline or an older server: the button below reports problems.
    checkApk().catch(() => undefined);
  }, [checkApk]);

  const download = (apk: LatestApk) => {
    Linking.openURL(apk.url).catch(() => Alert.alert("Couldn't open the download", 'Please try again.'));
  };

  const running = Updates.isEmbeddedLaunch
    ? 'Built-in'
    : `${Updates.updateId?.slice(0, 8) ?? '—'}${
        Updates.createdAt
          ? ` · ${Updates.createdAt.toLocaleDateString('en-IN', { day: 'numeric', month: 'short' })}`
          : ''
      }`;

  const check = async () => {
    setBusy(true);
    try {
      const result = await Updates.checkForUpdateAsync();
      if (!result.isAvailable) {
        const apk = await checkApk();
        if (apk) {
          const expired = isExpired(apk);
          Alert.alert(
            'New APK available',
            expired ? EXPIRED : `Version ${apk.version} has to be installed. This one no longer gets updates.`,
            expired ? undefined : [{ text: 'Later', style: 'cancel' }, { text: 'Download', onPress: () => download(apk) }]
          );
          return;
        }
        Alert.alert('Up to date', `No newer update on ${Updates.channel ?? 'this channel'}.`);
        return;
      }
      await Updates.fetchUpdateAsync();
      Alert.alert('Update downloaded', 'Restart now to use it, or it applies the next time the app starts.', [
        { text: 'Later', style: 'cancel' },
        { text: 'Restart', onPress: () => void Updates.reloadAsync() }
      ]);
    } catch (err) {
      Alert.alert("Couldn't check for updates", err instanceof Error ? err.message : 'Please try again.');
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      {newApk ? (
        <View style={[styles.action, styles.divider]}>
          <AppText weight="medium">New APK available · {newApk.version}</AppText>
          <AppText variant="caption" muted>
            {isExpired(newApk) ? EXPIRED : 'Install it to keep getting updates. This version no longer does.'}
          </AppText>
          {isExpired(newApk) ? null : (
            <Button size="sm" onPress={() => download(newApk)}>
              Download
            </Button>
          )}
        </View>
      ) : null}
      <View style={[styles.row, styles.divider]}>
        <AppText variant="caption" muted>Running</AppText>
        <AppText variant="caption" weight="medium" tabular>
          {running}
          {Updates.channel ? ` (${Updates.channel})` : ''}
        </AppText>
      </View>
      <View style={[styles.action, styles.divider]}>
        <AppText variant="caption" muted>
          {!Updates.isEnabled
            ? 'Updates are off in development.'
            : Updates.channel === 'preview'
              ? 'Updates install on their own. Check here to get one now.'
              : 'Updates install only when you ask.'}
        </AppText>
        <Button size="sm" variant="secondary" disabled={busy || !Updates.isEnabled} onPress={() => void check()}>
          {busy ? 'Checking…' : 'Check for updates'}
        </Button>
      </View>
    </>
  );
}

const styles = StyleSheet.create({
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.lg,
    paddingVertical: spacing.md
  },
  // stacked: side by side, the caption pushed the button out of the card
  action: {
    gap: spacing.sm,
    paddingVertical: spacing.md
  },
  divider: {
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: colors.border
  }
});

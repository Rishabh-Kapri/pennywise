import { useEffect } from 'react';
import { Linking } from 'react-native';
import AsyncStorage from '@react-native-async-storage/async-storage';
import { useNavigation } from '@react-navigation/native';
import type { NativeStackNavigationProp } from '@react-navigation/native-stack';
import type { RootStackParamList } from '../../navigation/types';
import { LINK_WIDGETS, refreshWidgets } from './refresh';
import { isNewLink, widgetTarget } from './widgetLinks';

const OPENED = 'pennywise_widget_links';

/** True the first time it sees a link. One at a time, so two calls can't both be first. */
let queue: Promise<unknown> = Promise.resolve();
function firstTime(url: string): Promise<boolean> {
  const check = queue.then(async () => {
    const { isNew, opened } = isNewLink(url, await AsyncStorage.getItem(OPENED));
    if (isNew) await AsyncStorage.setItem(OPENED, opened);
    return isNew;
  });
  queue = check.catch(() => undefined);
  return check;
}

/**
 * Opens what a tapped widget asked for, also when the tap started the app.
 *
 * Android hands an old link back after a JS reload and from Recents, which would
 * start the scanner again, so a link counts once and the widgets are redrawn
 * with new ones. `plugins/withLinkIntent.js` keeps the link of a tap that brings
 * back an app Android had killed.
 */
export function WidgetTaps() {
  const navigation = useNavigation<NativeStackNavigationProp<RootStackParamList>>();
  useEffect(() => {
    const open = (url: string) => {
      const target = widgetTarget(url);
      if (target === 'bills') navigation.navigate('Bills');
      else if (target) {
        const params = { open: target === 'scan-bill' ? 'scan' : 'add' } as const;
        navigation.navigate('Main', { screen: 'Transactions', params }, { pop: true });
      }
    };
    const redraw = () => void refreshWidgets(LINK_WIDGETS);
    const failed = (error: unknown) => console.log('[widget] link failed', error);

    const openStart = async () => {
      const url = await Linking.getInitialURL();
      if (url && widgetTarget(url) && (await firstTime(url))) open(url);
    };
    // Redrawn at every start: a force stop cancels the widgets' taps until then.
    openStart().catch(failed).finally(redraw);

    // Always a real tap, so it opens even if the widget wasn't redrawn since the last one.
    const subscription = Linking.addEventListener('url', ({ url }) => {
      if (!widgetTarget(url)) return;
      open(url);
      firstTime(url).catch(failed).finally(redraw);
    });
    return () => subscription.remove();
  }, [navigation]);
  return null;
}

import { useEffect } from 'react';
import { Linking } from 'react-native';
import AsyncStorage from '@react-native-async-storage/async-storage';
import { useNavigation } from '@react-navigation/native';
import type { NativeStackNavigationProp } from '@react-navigation/native-stack';
import type { RootStackParamList } from '../../navigation/types';
import { LINK_WIDGETS, refreshWidgets } from './refresh';
import { widgetTarget } from './widgetLinks';

const STARTED_BY = 'pennywise_widget_start';

/**
 * Opens what a tapped widget asked for, also when the tap started the app.
 *
 * Android keeps the link that started the app and hands it back after a JS
 * reload and when the app is reopened from Recents, which would start the
 * scanner again. So that link counts once, and the widgets are redrawn with new
 * links for the next tap.
 */
export function WidgetTaps() {
  const navigation = useNavigation<NativeStackNavigationProp<RootStackParamList>>();
  useEffect(() => {
    const open = (url: string | null) => {
      const target = widgetTarget(url);
      if (!target) return;
      if (target === 'bills') navigation.navigate('Bills');
      else {
        const params = { open: target === 'scan-bill' ? 'scan' : 'add' } as const;
        navigation.navigate('Main', { screen: 'Transactions', params }, { pop: true });
      }
    };
    const openStart = async () => {
      const url = await Linking.getInitialURL();
      if (!url || !widgetTarget(url) || url === (await AsyncStorage.getItem(STARTED_BY))) return;
      await AsyncStorage.setItem(STARTED_BY, url);
      open(url);
      await refreshWidgets(LINK_WIDGETS);
    };
    openStart().catch((error: unknown) => console.log('[widget] start link failed', error));
    const subscription = Linking.addEventListener('url', ({ url }) => open(url));
    return () => subscription.remove();
  }, [navigation]);
  return null;
}

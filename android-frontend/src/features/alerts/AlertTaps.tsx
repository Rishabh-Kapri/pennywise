import { useEffect, useRef } from 'react';
import { useNavigation } from '@react-navigation/native';
import type { NativeStackNavigationProp } from '@react-navigation/native-stack';
import * as Notifications from 'expo-notifications';
import { useAppSelector } from '../../app/hooks';
import type { RootStackParamList } from '../../navigation/types';
import { openAlert } from './alertScreen';

/** Opens the screen behind a tapped reminder, also when the tap started the app. */
export function AlertTaps() {
  const navigation = useNavigation<NativeStackNavigationProp<RootStackParamList>>();
  const budgetId = useAppSelector((state) => state.budgets.selectedBudget?.id);
  const response = Notifications.useLastNotificationResponse();
  const handled = useRef<string>(undefined);
  useEffect(() => {
    if (!response || !budgetId) return;
    const { identifier, content } = response.notification.request;
    if (content.data?.type !== 'alert' || handled.current === identifier) return;
    handled.current = identifier;
    // kept across a restart otherwise, which would open it again
    Notifications.clearLastNotificationResponse();
    // The screens show the selected budget, so another one's reminder isn't there.
    if (content.data.budgetId === budgetId) openAlert(navigation, content.data.kind);
  }, [response, budgetId, navigation]);
  return null;
}

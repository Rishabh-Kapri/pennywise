import { Pressable, StyleSheet, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import type { NativeStackNavigationProp } from '@react-navigation/native-stack';
import { AppText } from '../../components/AppText';
import { Button } from '../../components/Button';
import { Card } from '../../components/Card';
import { Screen } from '../../components/Screen';
import { StackHeader } from '../../components/StackHeader';
import type { RootStackParamList } from '../../navigation/types';
import { colors, spacing } from '../../theme';
import { MessagesToReview } from '../jobs/components/MessagesToReview';
import { formatAgo } from '../jobs/jobText';
import { alertScreen } from './alertScreen';
import { useAlerts } from './useAlerts';

/** Reminders about payments, money owed and email sync, then messages to review. */
export function AlertsScreen() {
  const navigation = useNavigation<NativeStackNavigationProp<RootStackParamList>>();
  const { alerts, unread, markRead } = useAlerts();
  return (
    <Screen style={{ gap: spacing.lg }}>
      <StackHeader title="Notifications" />
      <MessagesToReview onPress={() => navigation.navigate('Jobs', { view: 'review' })} />
      {alerts.length === 0 ? (
        <AppText muted>No reminders. Payments that are due, late or need a look show up here.</AppText>
      ) : null}
      {alerts.map((a) => (
        <Pressable
          key={a.id}
          accessibilityRole="button"
          onPress={() => {
            markRead(a.id);
            navigation.navigate(alertScreen(a.kind));
          }}
        >
          <Card style={styles.row}>
            <View style={[styles.dot, a.read && styles.read]} />
            <View style={styles.text}>
              <AppText weight={a.read ? undefined : 'medium'}>{a.title}</AppText>
              <AppText variant="caption" muted>
                {a.body}
              </AppText>
              <AppText variant="caption" tone="faint">
                {formatAgo(a.createdAt)}
              </AppText>
            </View>
          </Card>
        </Pressable>
      ))}
      {unread ? (
        <Button variant="ghost" size="sm" onPress={() => markRead()}>
          Mark all read
        </Button>
      ) : null}
    </Screen>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: 'row', gap: spacing.md },
  text: { flex: 1, minWidth: 0, gap: 2 },
  dot: { width: 7, height: 7, borderRadius: 4, marginTop: 7, backgroundColor: colors.primary },
  read: { backgroundColor: 'transparent' }
});

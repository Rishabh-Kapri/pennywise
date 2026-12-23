import { StyleSheet, View } from 'react-native';
import { Bell } from 'lucide-react-native';
import { useFocusEffect, useNavigation } from '@react-navigation/native';
import type { NativeStackNavigationProp } from '@react-navigation/native-stack';
import { CircleButton } from '../../components/Blocks';
import type { RootStackParamList } from '../../navigation/types';
import { colors } from '../../theme';
import { useAlerts } from './useAlerts';

/** Home's way into notifications, dotted while a reminder is unread. */
export function AlertBell() {
  const navigation = useNavigation<NativeStackNavigationProp<RootStackParamList>>();
  const { unread, reload } = useAlerts();
  useFocusEffect(reload);
  return (
    <View>
      <CircleButton
        label={unread ? `Notifications: ${unread} unread` : 'Notifications'}
        size={38}
        onPress={() => navigation.navigate('Alerts')}
      >
        <Bell size={18} color={colors.text} />
      </CircleButton>
      {unread ? <View pointerEvents="none" style={styles.dot} /> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  dot: { position: 'absolute', top: 1, right: 1, width: 9, height: 9, borderRadius: 5, backgroundColor: colors.primary }
});

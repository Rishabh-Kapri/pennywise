import { Image, Pressable, StyleSheet, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { Sparkles, UserRound } from 'lucide-react-native';
import { useAppSelector } from '../../../app/hooks';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { colors } from '../../../theme';
import { formatToday } from '../../../utils/date';
import { AlertBell } from '../../alerts/AlertBell';
import type { RootNavigation } from '../../../navigation/types';

function greeting() {
  const hour = new Date().getHours();
  if (hour < 12) return 'Good morning';
  if (hour < 17) return 'Good afternoon';
  return 'Good evening';
}

export function DashboardHeader() {
  const navigation = useNavigation<RootNavigation>();
  const user = useAppSelector((state) => state.auth.user);
  const budgetName = useAppSelector((state) => state.budgets.selectedBudget?.name);
  const firstName = user?.name?.trim().split(/\s+/)[0];

  return (
    <View style={layout.rowMd}>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel="Open settings"
        style={({ pressed }) => [styles.avatarButton, pressed && layout.pressed]}
        onPress={() => navigation.navigate('Settings')}
      >
        {user?.picture ? (
          <Image source={{ uri: user.picture }} style={styles.avatar} />
        ) : (
          <UserRound size={20} color={colors.primary} />
        )}
      </Pressable>
      <View style={layout.grow}>
        <AppText variant="heading" numberOfLines={1}>{`${greeting()}${firstName ? `, ${firstName}` : ''}`}</AppText>
        <Caption numberOfLines={1}>
          {[budgetName, formatToday()].filter(Boolean).join(' · ')}
        </Caption>
      </View>
      <AlertBell />
      <Pressable
        accessibilityRole="button"
        accessibilityLabel="Ask Penny"
        style={({ pressed }) => [styles.headerButton, pressed && layout.pressed]}
        onPress={() => navigation.navigate('Penny')}
      >
        <Sparkles size={18} color={colors.text} />
      </Pressable>
    </View>
  );
}

const styles = StyleSheet.create({
  avatarButton: {
    width: 44,
    height: 44,
    borderRadius: 22,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.primaryMuted,
    overflow: 'hidden'
  },
  avatar: {
    width: 44,
    height: 44,
    borderRadius: 22
  },
  headerButton: {
    width: 44,
    height: 44,
    borderRadius: 22,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.surface
  }
});

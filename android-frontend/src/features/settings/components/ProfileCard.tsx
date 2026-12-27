import { Image, StyleSheet, View } from 'react-native';
import { UserRound } from 'lucide-react-native';
import { useAppSelector } from '../../../app/hooks';
import { Card } from '../../../components/Card';
import { AppText, Caption } from '../../../components/AppText';
import { IconTile } from '../../../components/IconTile';
import { colors, spacing } from '../../../theme';

export function ProfileCard() {
  const user = useAppSelector((state) => state.auth.user);

  return (
    <Card style={styles.profileCard}>
      {user?.picture ? (
        <Image source={{ uri: user.picture }} style={styles.profilePhoto} />
      ) : (
        <IconTile size={52}>
          <UserRound color={colors.primary} size={24} />
        </IconTile>
      )}
      <View style={styles.profileMain}>
        <AppText variant="heading">{user?.name ?? 'Pennywise user'}</AppText>
        <Caption>{user?.email ?? 'Signed in'}</Caption>
        <AppText variant="caption" tone="faint">Signed in with Google</AppText>
      </View>
    </Card>
  );
}

const styles = StyleSheet.create({
  profileCard: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.lg
  },
  profilePhoto: {
    width: 52,
    height: 52,
    borderRadius: 26
  },
  profileMain: {
    flex: 1,
    gap: 2
  }
});

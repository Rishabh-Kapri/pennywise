import { StyleSheet, View } from 'react-native';
import { colors, spacing } from '../theme';
import { Caption } from './AppText';
import { PennywiseMark } from './PennywiseMark';

export function LoadingStateView({ label = 'Loading' }: { label?: string }) {
  return (
    <View style={styles.container}>
      <PennywiseMark size={56} animated />
      <Caption>{label}</Caption>
    </View>
  );
}

const styles = StyleSheet.create({
  container: {
    flex: 1,
    minHeight: 240,
    alignItems: 'center',
    justifyContent: 'center',
    gap: spacing.md,
    backgroundColor: colors.background
  }
});

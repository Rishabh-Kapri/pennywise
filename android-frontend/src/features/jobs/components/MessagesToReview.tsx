import { Pressable, StyleSheet } from 'react-native';
import { ChevronRight, Inbox } from 'lucide-react-native';
import { AppText } from '../../../components/AppText';
import { colors, radii, spacing } from '../../../theme';
import { useReviewInbox } from '../hooks/useReviewInbox';
import { plural } from '../jobText';

/** Home's way into Review. Shows only while bank messages are waiting. */
export function MessagesToReview({ onPress }: { onPress: () => void }) {
  // Only the count is shown, so one message is enough to ask for.
  const { count } = useReviewInbox(1);
  if (count === 0) return null;
  return (
    <Pressable accessibilityRole="button" style={({ pressed }) => [styles.row, pressed && styles.pressed]} onPress={onPress}>
      <Inbox size={18} color={colors.primary} />
      <AppText weight="medium" numberOfLines={1} style={styles.text}>
        {plural(count, 'bank message', 'bank messages')} to review
      </AppText>
      <ChevronRight size={16} color={colors.muted} />
    </Pressable>
  );
}

const styles = StyleSheet.create({
  row: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    paddingHorizontal: 14,
    paddingVertical: spacing.md,
    borderRadius: radii.lg,
    backgroundColor: colors.surface
  },
  pressed: { opacity: 0.7 },
  text: { flex: 1, minWidth: 0 }
});

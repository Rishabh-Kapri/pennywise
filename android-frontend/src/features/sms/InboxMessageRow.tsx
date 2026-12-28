import { memo } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { Square, SquareCheck } from 'lucide-react-native';
import { AppText, Caption } from '../../components/AppText';
import { layout } from '../../components/layout';
import { colors, spacing } from '../../theme';
import { formatRelativeDay, todayKey } from '../../utils/date';
import type { InboxSms } from './smsImport';

/** "Yesterday, 4:05 pm" in the phone's time. */
function when(receivedAt: string): string {
  const at = new Date(receivedAt);
  const hour = at.getHours();
  const time = `${hour % 12 || 12}:${String(at.getMinutes()).padStart(2, '0')} ${hour < 12 ? 'am' : 'pm'}`;
  return `${formatRelativeDay(todayKey(at))}, ${time}`;
}

/** One message of the inbox, with a box to tick. */
export const InboxMessageRow = memo(function InboxMessageRow({
  message,
  on,
  sent,
  disabled,
  onToggle
}: {
  message: InboxSms;
  on: boolean;
  sent: boolean;
  disabled: boolean;
  onToggle: (id: string) => void;
}) {
  return (
    <Pressable
      accessibilityRole="checkbox"
      accessibilityState={{ checked: on, disabled: disabled || sent }}
      disabled={disabled || sent}
      onPress={() => onToggle(message.id)}
      style={({ pressed }) => [styles.message, pressed && layout.pressed, sent && styles.sent]}
    >
      {on || sent ? (
        <SquareCheck size={20} color={sent ? colors.success : colors.primary} />
      ) : (
        <Square size={20} color={colors.faint} />
      )}
      <View style={layout.grow}>
        <View style={layout.rowSm}>
          <AppText weight="medium" numberOfLines={1} style={layout.grow}>
            {message.payload.sender}
          </AppText>
          <Caption>{sent ? 'Sent' : when(message.payload.receivedAt)}</Caption>
        </View>
        <Caption numberOfLines={on ? undefined : 3}>{message.payload.body}</Caption>
      </View>
    </Pressable>
  );
});

const styles = StyleSheet.create({
  message: {
    flexDirection: 'row',
    gap: spacing.md,
    paddingVertical: spacing.md
  },
  sent: {
    opacity: 0.55
  }
});

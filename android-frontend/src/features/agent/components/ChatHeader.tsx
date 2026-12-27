import { Pressable, StyleSheet, View } from 'react-native';
import { ChevronLeft, MessagesSquare, Plus } from 'lucide-react-native';
import { useNavigation } from '@react-navigation/native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { colors, spacing } from '../../../theme';
import type { AgentChatHistoryItem } from '../types';
import { AGENT_NAME } from '../agentEvents';
import { pressStyles } from './pressStyles';

export function ChatHeader({
  conversation,
  isSending,
  onToggleHistory,
  onNewChat
}: {
  conversation?: AgentChatHistoryItem;
  isSending: boolean;
  onToggleHistory: () => void;
  onNewChat: () => void;
}) {
  const navigation = useNavigation();
  return (
    <View style={styles.header}>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel="Go back"
        style={({ pressed }) => [styles.agentMark, pressed && pressStyles.pressed]}
        onPress={() => navigation.goBack()}
      >
        <ChevronLeft size={20} color={colors.text} />
      </Pressable>
      <View style={layout.growDense}>
        <AppText variant="heading" numberOfLines={1}>
          {conversation?.title ?? AGENT_NAME}
        </AppText>
        {conversation ? <Caption numberOfLines={1}>{AGENT_NAME}</Caption> : null}
      </View>
      <View style={layout.rowSm}>
        {/* Openable even with no chats: the sheet has its own empty state, which
            reads better than a button that looks broken because it is disabled. */}
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Open chat history"
          disabled={isSending}
          style={({ pressed }) => [layout.iconButtonMd, isSending && pressStyles.disabled, pressed && pressStyles.pressed]}
          onPress={onToggleHistory}
        >
          <MessagesSquare size={18} color={colors.text} />
        </Pressable>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Start new chat"
          disabled={isSending}
          style={({ pressed }) => [layout.iconButtonMd, isSending && pressStyles.disabled, pressed && pressStyles.pressed]}
          onPress={onNewChat}
        >
          <Plus size={18} color={colors.text} />
        </Pressable>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  header: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    paddingHorizontal: spacing.xl,
    paddingTop: spacing.lg,
    paddingBottom: spacing.md
  },
  agentMark: {
    width: 40,
    height: 40,
    alignItems: 'center',
    justifyContent: 'center',
    borderRadius: 20,
    backgroundColor: colors.surfaceStrong
  }
});

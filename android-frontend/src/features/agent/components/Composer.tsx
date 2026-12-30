import { useEffect, useState } from 'react';
import { Keyboard, Pressable, StyleSheet, TextInput, View } from 'react-native';
import { ChevronDown, Send, Square } from 'lucide-react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';
import { AppText } from '../../../components/AppText';
import { colors, spacing } from '../../../theme';
import { shortModelName } from '../chatModels';
import type { Chat } from '../useAgentChat';
import { AGENT_NAME } from '../agentEvents';
import { pressStyles } from './pressStyles';

export function Composer({
  value,
  onChange,
  chat,
  onPickModel,
  onSend
}: {
  value: string;
  onChange: (value: string) => void;
  chat: Chat;
  onPickModel: () => void;
  onSend: () => void;
}) {
  const insets = useSafeAreaInsets();
  const [isKeyboardVisible, setIsKeyboardVisible] = useState(false);
  const canSubmit = chat.canSend && Boolean(value.trim());

  useEffect(() => {
    const show = Keyboard.addListener('keyboardDidShow', () => setIsKeyboardVisible(true));
    const hide = Keyboard.addListener('keyboardDidHide', () => setIsKeyboardVisible(false));
    return () => {
      show.remove();
      hide.remove();
    };
  }, []);

  return (
    <View style={[styles.composer, isKeyboardVisible ? styles.composerKeyboard : { marginBottom: spacing.md + insets.bottom }]}>
      <TextInput
        value={value}
        editable={chat.hasBudget}
        placeholder={chat.hasBudget ? `Message ${AGENT_NAME}` : 'Select a budget to chat'}
        placeholderTextColor={colors.muted}
        style={styles.composerInput}
        // Questions run long; a single-line field scrolled them
        // sideways. Send is the button, so Enter inserts a newline.
        multiline
        textAlignVertical="top"
        onChangeText={onChange}
      />

      <View style={styles.composerFooterRow}>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Select agent model"
          disabled={!chat.canSend}
          style={({ pressed }) => [styles.modelButton, !chat.canSend && pressStyles.disabled, pressed && pressStyles.pressed]}
          onPress={onPickModel}
        >
          <AppText muted numberOfLines={1} style={styles.modelButtonText}>
            {chat.model ? shortModelName(chat.model) : chat.models ? 'No model' : 'Model'}
          </AppText>
          <ChevronDown size={14} color={colors.muted} />
        </Pressable>
        {chat.isAnswering ? (
          <Pressable
            accessibilityRole="button"
            accessibilityLabel="Stop answering"
            disabled={!chat.canStop}
            style={({ pressed }) => [
              styles.sendButton,
              !chat.canStop && pressStyles.disabled,
              pressed && pressStyles.pressed
            ]}
            onPress={() => void chat.stop()}
          >
            <Square size={15} color={colors.onPrimary} fill={colors.onPrimary} />
          </Pressable>
        ) : (
          <Pressable
            accessibilityRole="button"
            accessibilityLabel="Send message"
            disabled={!canSubmit}
            style={({ pressed }) => [
              styles.sendButton,
              !canSubmit && pressStyles.disabled,
              pressed && pressStyles.pressed
            ]}
            onPress={onSend}
          >
            <Send size={17} color={colors.onPrimary} />
          </Pressable>
        )}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  composer: {
    gap: spacing.md,
    marginHorizontal: spacing.lg,
    marginTop: spacing.md,
    marginBottom: spacing.md,
    padding: spacing.lg,
    borderRadius: 24,
    backgroundColor: colors.surface
  },
  // The tab bar hides while the keyboard is open, so drop the clearance.
  composerKeyboard: {
    marginBottom: spacing.md
  },
  composerInput: {
    minHeight: 42,
    maxHeight: 132,
    padding: 0,
    color: colors.text,
    fontSize: 16,
    lineHeight: 21
  },
  composerFooterRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'flex-end',
    gap: spacing.md
  },
  modelButton: {
    flexDirection: 'row',
    alignItems: 'center',
    flexShrink: 1,
    gap: spacing.xs,
    minHeight: 38,
    maxWidth: '72%',
    paddingHorizontal: spacing.sm,
    borderRadius: 999
  },
  modelButtonText: {
    flexShrink: 1,
    fontSize: 14
  },
  sendButton: {
    width: 40,
    height: 40,
    alignItems: 'center',
    justifyContent: 'center',
    borderRadius: 20,
    backgroundColor: colors.primary
  }
});

import { useState } from 'react';
import { ActivityIndicator, Modal, Pressable, ScrollView, StyleSheet, View } from 'react-native';
import { Trash2, X } from 'lucide-react-native';
import { useAppDispatch } from '../../../app/hooks';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { colors, radii, spacing } from '../../../theme';
import { deleteAgentConversation } from '../store/agentSlice';
import type { AgentChatHistoryItem } from '../types';
import { AGENT_NAME } from '../agentEvents';
import { pressStyles } from './pressStyles';

function DeleteChatDialog({
  conversation,
  isDeleting,
  onConfirm,
  onCancel
}: {
  conversation: AgentChatHistoryItem | null;
  isDeleting: boolean;
  onConfirm: () => void;
  onCancel: () => void;
}) {
  return (
    <Modal
      transparent
      visible={Boolean(conversation)}
      animationType="fade"
      onRequestClose={onCancel}
    >
      <View style={styles.confirmBackdrop}>
        <View style={styles.confirmDialog}>
          <AppText weight="bold" style={styles.confirmTitle}>
            Delete chat?
          </AppText>
          <AppText muted style={styles.confirmText}>
            This will remove "{conversation?.title?.trim() || 'this chat'}" from your chat history.
          </AppText>
          <View style={styles.confirmActions}>
            <Pressable
              accessibilityRole="button"
              disabled={isDeleting}
              style={({ pressed }) => [
                styles.confirmCancelButton,
                isDeleting && pressStyles.disabled,
                pressed && pressStyles.pressed
              ]}
              onPress={onCancel}
            >
              <AppText weight="semibold">Cancel</AppText>
            </Pressable>
            <Pressable
              accessibilityRole="button"
              disabled={isDeleting}
              style={({ pressed }) => [
                styles.confirmDeleteButton,
                isDeleting && pressStyles.disabled,
                pressed && pressStyles.pressed
              ]}
              onPress={onConfirm}
            >
              {isDeleting ? (
                <ActivityIndicator size="small" color={colors.danger} />
              ) : (
                <AppText weight="bold" style={layout.textDanger}>
                  Delete
                </AppText>
              )}
            </Pressable>
          </View>
        </View>
      </View>
    </Modal>
  );
}

/** The budget's earlier chats, to open one or delete it. */
export function ChatHistorySheet({
  visible,
  conversations,
  currentId,
  locked,
  onOpen,
  onClose
}: {
  visible: boolean;
  conversations: AgentChatHistoryItem[];
  currentId?: string | null;
  /** a message is on its way, so nothing can be deleted */
  locked: boolean;
  onOpen: (conversationId: string) => void;
  onClose: () => void;
}) {
  const dispatch = useAppDispatch();
  const [conversationToDelete, setConversationToDelete] = useState<AgentChatHistoryItem | null>(null);
  const [isDeleting, setIsDeleting] = useState(false);

  const requestDelete = (conversation: AgentChatHistoryItem) => {
    if (!locked && !isDeleting) setConversationToDelete(conversation);
  };

  const cancelDelete = () => {
    if (!isDeleting) setConversationToDelete(null);
  };

  const confirmDelete = async () => {
    if (!conversationToDelete || isDeleting) {
      return;
    }

    setIsDeleting(true);
    try {
      await dispatch(deleteAgentConversation(conversationToDelete.id)).unwrap();
      setConversationToDelete(null);
      onClose();
    } finally {
      setIsDeleting(false);
    }
  };

  return (
    <>
      <Modal
        transparent
        visible={visible}
        animationType="slide"
        onRequestClose={onClose}
      >
        <View style={styles.sheetBackdrop}>
          <Pressable
            accessibilityLabel="Close chat history"
            style={layout.fill}
            onPress={onClose}
          />
          <View style={styles.sheet}>
            <View style={layout.rowMd}>
              <AppText variant="heading" style={layout.fill}>
                Chats
              </AppText>
              <Pressable
                accessibilityRole="button"
                accessibilityLabel="Close chat history"
                hitSlop={10}
                style={({ pressed }) => [layout.iconButtonMd, pressed && pressStyles.pressed]}
                onPress={onClose}
              >
                <X size={18} color={colors.text} />
              </Pressable>
            </View>

            {conversations.length === 0 ? (
              <Caption style={styles.sheetEmpty}>
                No chats yet. Ask {AGENT_NAME} something and it will show up here.
              </Caption>
            ) : (
              <ScrollView style={styles.historyScroll} showsVerticalScrollIndicator={false}>
                {conversations.map((conversation) => (
                  <View
                    key={conversation.id}
                    style={[
                      styles.historyRow,
                      conversation.id === currentId && styles.optionActive
                    ]}
                  >
                    <Pressable
                      accessibilityRole="button"
                      style={({ pressed }) => [styles.historyOption, pressed && pressStyles.pressed]}
                      onPress={() => onOpen(conversation.id)}
                    >
                      <AppText numberOfLines={2}>{conversation.title}</AppText>
                    </Pressable>
                    <Pressable
                      accessibilityRole="button"
                      accessibilityLabel={`Delete ${conversation.title}`}
                      disabled={isDeleting}
                      style={({ pressed }) => [
                        styles.historyDeleteButton,
                        isDeleting && pressStyles.disabled,
                        pressed && pressStyles.pressed
                      ]}
                      onPress={() => requestDelete(conversation)}
                    >
                      <Trash2 size={16} color={colors.danger} />
                    </Pressable>
                  </View>
                ))}
              </ScrollView>
            )}
          </View>
        </View>
      </Modal>

      <DeleteChatDialog
        conversation={conversationToDelete}
        isDeleting={isDeleting}
        onConfirm={confirmDelete}
        onCancel={cancelDelete}
      />
    </>
  );
}

const styles = StyleSheet.create({
  historyScroll: {
    flexGrow: 0
  },
  historyRow: {
    flexDirection: 'row',
    alignItems: 'center',
    minHeight: 44,
    borderRadius: radii.md
  },
  historyOption: {
    flex: 1,
    minHeight: 44,
    justifyContent: 'center',
    paddingLeft: spacing.md,
    paddingRight: spacing.sm,
    paddingVertical: spacing.sm
  },
  historyDeleteButton: {
    width: 38,
    height: 38,
    alignItems: 'center',
    justifyContent: 'center',
    borderRadius: radii.md
  },
  optionActive: {
    backgroundColor: colors.surfaceTertiary
  },
  sheetBackdrop: {
    flex: 1,
    justifyContent: 'flex-end',
    backgroundColor: colors.scrim
  },
  sheet: {
    maxHeight: '70%',
    backgroundColor: colors.background,
    borderTopLeftRadius: radii.xl,
    borderTopRightRadius: radii.xl,
    paddingHorizontal: spacing.lg,
    paddingTop: spacing.lg,
    paddingBottom: spacing.xl,
    gap: spacing.md
  },
  sheetEmpty: {
    paddingVertical: spacing.lg
  },
  confirmBackdrop: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    padding: spacing.lg,
    backgroundColor: 'rgba(0, 0, 0, 0.48)'
  },
  confirmDialog: {
    width: '100%',
    maxWidth: 360,
    gap: spacing.md,
    padding: spacing.xl,
    borderRadius: radii.xl,
    backgroundColor: colors.surface
  },
  confirmTitle: {
    fontSize: 18,
    lineHeight: 24
  },
  confirmText: {
    lineHeight: 21
  },
  confirmActions: {
    flexDirection: 'row',
    justifyContent: 'flex-end',
    gap: spacing.md
  },
  confirmCancelButton: {
    minHeight: 42,
    justifyContent: 'center',
    paddingHorizontal: spacing.lg,
    borderRadius: radii.full,
    backgroundColor: colors.surfaceStrong
  },
  confirmDeleteButton: {
    minWidth: 88,
    minHeight: 42,
    alignItems: 'center',
    justifyContent: 'center',
    paddingHorizontal: spacing.lg,
    borderRadius: radii.full,
    backgroundColor: colors.dangerMuted
  }
});

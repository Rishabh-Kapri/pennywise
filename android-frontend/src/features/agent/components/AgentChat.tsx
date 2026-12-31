import { useCallback, useRef, useState } from 'react';
import { FlatList, Keyboard, KeyboardAvoidingView, StyleSheet, type ListRenderItem } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';
import { layout } from '../../../components/layout';
import { PickerModal } from '../../../components/Picker';
import { spacing } from '../../../theme';
import { AI_PROVIDERS, type AIProviderName } from '../../ai/llmSetup';
import { modelKey } from '../chatModels';
import type { AgentChatMessage } from '../types';
import { useAgentChat } from '../useAgentChat';
import { ChatMessage } from './ChatMessage';
import { ChatHeader } from './ChatHeader';
import { ChatEmptyState } from './ChatEmptyState';
import { Composer } from './Composer';
import { ChatHistorySheet } from './ChatHistorySheet';

export function AgentChat() {
  const chat = useAgentChat();
  const [isHistoryOpen, setIsHistoryOpen] = useState(false);
  const [isModelOpen, setIsModelOpen] = useState(false);
  const [draft, setDraft] = useState('');
  const messagesListRef = useRef<FlatList<AgentChatMessage>>(null);

  const submitMessage = (message: string) => {
    const trimmedMessage = message.trim();
    if (!trimmedMessage || !chat.canSend) {
      return;
    }

    setDraft('');
    // Dismiss instead of refocusing: reopening the keyboard right after
    // sending hides the reply that just arrived.
    Keyboard.dismiss();
    setIsHistoryOpen(false);
    chat.send(trimmedMessage);
  };

  /** Moves to another chat, unless a message is on its way. An answer still coming goes on in its own. */
  const leaveChat = (goTo: () => void) => {
    if (chat.isSending) {
      return;
    }

    setIsHistoryOpen(false);
    setIsModelOpen(false);
    setDraft('');
    goTo();
  };

  const renderMessage = useCallback<ListRenderItem<AgentChatMessage>>(({ item }) => <ChatMessage message={item} />, []);

  return (
    <>
      <SafeAreaView style={layout.canvas} edges={['top', 'left', 'right']}>
        <KeyboardAvoidingView style={layout.canvas} behavior="padding" keyboardVerticalOffset={0}>
          <ChatHeader
            conversation={chat.conversation}
            isSending={chat.isSending}
            onToggleHistory={() => setIsHistoryOpen((open) => !open)}
            onNewChat={() => leaveChat(chat.startNew)}
          />

          <FlatList
            ref={messagesListRef}
            data={chat.messages}
            keyExtractor={(item) => item.id}
            renderItem={renderMessage}
            style={layout.canvas}
            contentContainerStyle={[styles.messagesContent, chat.messages.length === 0 && styles.emptyMessagesContent]}
            onContentSizeChange={() => messagesListRef.current?.scrollToEnd({ animated: true })}
            keyboardShouldPersistTaps="handled"
            ListEmptyComponent={<ChatEmptyState disabled={!chat.canSend} onAsk={submitMessage} />}
          />

          <Composer
            value={draft}
            onChange={setDraft}
            chat={chat}
            onPickModel={() => {
              chat.refreshModels();
              setIsModelOpen(true);
            }}
            onSend={() => submitMessage(draft)}
          />
        </KeyboardAvoidingView>
      </SafeAreaView>

      <PickerModal
        visible={isModelOpen}
        title="Model"
        options={(chat.models ?? []).map((model) => ({
          id: modelKey(model),
          label: model.name,
          sublabel: AI_PROVIDERS[model.provider as AIProviderName]?.label ?? model.provider
        }))}
        selectedId={chat.model && modelKey(chat.model)}
        searchPlaceholder="Search models"
        onSelect={(key) => {
          if (key) chat.selectModel(key);
          setIsModelOpen(false);
        }}
        onClose={() => setIsModelOpen(false)}
      />

      <ChatHistorySheet
        visible={isHistoryOpen}
        conversations={chat.conversations}
        currentId={chat.conversationId}
        locked={chat.isSending}
        onOpen={(id) => leaveChat(() => chat.open(id))}
        onClose={() => setIsHistoryOpen(false)}
      />
    </>
  );
}

const styles = StyleSheet.create({
  messagesContent: {
    flexGrow: 1,
    gap: spacing.md,
    padding: spacing.lg
  },
  // Anchored to the composer rather than floated in the middle: the block is
  // the first thing you act on, so it belongs next to the thing you type in.
  emptyMessagesContent: {
    justifyContent: 'flex-end'
  }
});

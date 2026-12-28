import type { AgentChatHistoryItem, AgentChatMessage, AgentConversation, AgentState } from '../types';

export function cloneChatMessages(messages: AgentChatMessage[]) {
  return messages.map((message) => ({
    ...message,
    parts: message.parts?.map((part) => ({ ...part }))
  }));
}

export function chatTitleFromMessages(messages: AgentChatMessage[]) {
  const firstUserMessage = messages.find((message) => message.role === 'user')?.text.trim();
  if (!firstUserMessage) {
    return 'New chat';
  }

  return firstUserMessage.length > 42 ? `${firstUserMessage.slice(0, 39)}...` : firstUserMessage;
}

function chatTitleFromConversation(conversation: AgentConversation) {
  return conversation.title?.trim();
}

export function moveConversationToFront(state: AgentState, conversationId: string) {
  state.chatHistoryOrder = [conversationId, ...state.chatHistoryOrder.filter((id) => id !== conversationId)];
}

export function upsertChatHistory(
  state: AgentState,
  conversationId: string,
  overrides: Partial<Pick<AgentChatHistoryItem, 'title' | 'metadata' | 'streamId' | 'updatedAt'>> = {}
) {
  const existing = state.chatHistoryById[conversationId];
  const title = overrides.title?.trim() || existing?.title || chatTitleFromMessages(state.messages);

  state.chatHistoryById[conversationId] = {
    id: conversationId,
    title,
    messages: cloneChatMessages(state.messages),
    metadata: overrides.metadata ?? existing?.metadata,
    streamId: overrides.streamId ?? existing?.streamId ?? state.currentStreamId ?? undefined,
    updatedAt: overrides.updatedAt ?? existing?.updatedAt
  };
  moveConversationToFront(state, conversationId);
}

export function mergeConversationHistory(state: AgentState, conversations: AgentConversation[]) {
  syncCurrentChatHistory(state);

  const listedConversationIds = new Set<string>();
  const listedOrder: string[] = [];

  for (const conversation of conversations) {
    const existing = state.chatHistoryById[conversation.id];
    listedConversationIds.add(conversation.id);
    listedOrder.push(conversation.id);

    state.chatHistoryById[conversation.id] = {
      id: conversation.id,
      title: chatTitleFromConversation(conversation) || existing?.title || 'New chat',
      messages: existing ? cloneChatMessages(existing.messages) : [],
      metadata: conversation.metadata ?? existing?.metadata,
      streamId: existing?.streamId ?? conversation.id,
      updatedAt: conversation.updatedAt
    };
  }

  if (
    state.currentConversationId &&
    !listedConversationIds.has(state.currentConversationId) &&
    (state.chatHistoryById[state.currentConversationId]?.messages.length ?? 0) > 0
  ) {
    listedOrder.unshift(state.currentConversationId);
  }

  state.chatHistoryOrder = listedOrder;
}

export function syncCurrentChatHistory(state: AgentState) {
  if (!state.currentConversationId) {
    return;
  }

  upsertChatHistory(state, state.currentConversationId);
}

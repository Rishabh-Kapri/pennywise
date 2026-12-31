import { AgentMessageKind } from '../protocol';
import type { AgentChatMessage, AgentState, ChatRun, MessagePart } from '../types/agent.types';

export function nextMessageID(state: AgentState, prefix: string) {
  state.nextMessageId += 1;
  return `${prefix}-${state.nextMessageId}`;
}

/** A chat's messages: the open one's, or those of one kept in the history. */
export function messagesOf(state: AgentState, conversationId: string) {
  return conversationId === state.currentConversationId
    ? state.messages
    : state.chatHistoryById[conversationId]?.messages;
}

export function appendAssistantMessage(
  state: AgentState,
  messages: AgentChatMessage[],
  message: Omit<AgentChatMessage, 'id' | 'role'>,
) {
  messages.push({
    id: nextMessageID(state, 'agent-message'),
    role: 'assistant',
    ...message,
  });
}

function findAssistantMessageForStream(messages: AgentChatMessage[], messageId?: string) {
  if (messageId) {
    return [...messages]
      .reverse()
      .find(
        (message) =>
          message.role === 'assistant' && (message.streamMessageId === messageId || message.id === messageId),
      );
  }
  const lastMessage = messages[messages.length - 1];
  return lastMessage?.role === 'assistant' ? lastMessage : undefined;
}

/** The message a stream event belongs to, started here when it's the first one. */
export function streamTarget(state: AgentState, messages: AgentChatMessage[], messageId?: string, runId?: string) {
  const existing = findAssistantMessageForStream(messages, messageId);
  if (existing) return existing;
  appendAssistantMessage(state, messages, {
    eventName: AgentMessageKind.text,
    text: '',
    parts: [],
    runId,
    streamMessageId: messageId,
  });
  return messages[messages.length - 1];
}

export function appendStreamText(message: AgentChatMessage, text: string) {
  const previousText = message.text;
  message.text += text;
  const parts = message.parts ?? (message.parts = previousText ? [{ type: 'TEXT', content: previousText }] : []);
  const lastPart = parts[parts.length - 1];
  if (lastPart?.type.toUpperCase() === 'TEXT') {
    lastPart.content = (lastPart.content ?? '') + text;
  } else {
    parts.push({ type: 'TEXT', content: text });
  }
}

export function updateToolPart(messages: AgentChatMessage[], incoming: MessagePart, messageId?: string) {
  // A provider may send the tool name before its call ID. Match that pending
  // entry when the completed event arrives, then keep its original position.
  const candidates = messages.filter(
    (message) => message.role === 'assistant' && (!messageId || message.streamMessageId === messageId),
  );
  for (const message of candidates) {
    const index =
      message.parts?.findIndex(
        (part) =>
          part.type.toUpperCase() === 'TOOL_CALL' &&
          ((incoming.id && part.id === incoming.id) ||
            (part.status === 'pending' && incoming.name && part.name === incoming.name)),
      ) ?? -1;
    if (index >= 0 && message.parts) {
      if (incoming.status === 'pending' && message.parts[index].status === 'completed') {
        return true;
      }
      message.parts[index] = { ...message.parts[index], ...incoming };
      return true;
    }
  }
  return false;
}

/**
 * A chat's saved messages. While its last answer is still coming, the question
 * and what was streamed stay as shown; so does an error, which is never saved.
 */
export function withUnsaved(saved: AgentChatMessage[], shown: AgentChatMessage[], run?: ChatRun) {
  const last = shown[shown.length - 1];
  const failed = last?.eventName === AgentMessageKind.error;
  if (!failed && !run?.isActive) return saved;
  const runId = failed ? last.runId : run?.id;
  if (!failed && runId && saved.some((message) => message.role === 'assistant' && message.runId === runId)) return saved;
  const asked = shown.map((message) => message.role).lastIndexOf('user');
  if (asked < 0) return saved;
  return [...saved.filter((message) => !runId || message.runId !== runId), ...shown.slice(asked)];
}

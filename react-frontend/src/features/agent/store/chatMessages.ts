import { AgentMessageKind } from '../protocol';
import type { AgentChatMessage, AgentState, MessagePart } from '../types/agent.types';

export function nextMessageID(state: AgentState, prefix: string) {
  state.nextMessageId += 1;
  return `${prefix}-${state.nextMessageId}`;
}

export function appendAssistantMessage(state: AgentState, message: Omit<AgentChatMessage, 'id' | 'role'>) {
  state.messages.push({
    id: nextMessageID(state, 'agent-message'),
    role: 'assistant',
    ...message,
  });
}

export function lastRunId(messages: AgentChatMessage[]) {
  return [...messages].reverse().find((message) => message.runId)?.runId ?? null;
}

function findAssistantMessageForStream(state: AgentState, messageId?: string) {
  if (messageId) {
    return [...state.messages]
      .reverse()
      .find(
        (message) =>
          message.role === 'assistant' && (message.streamMessageId === messageId || message.id === messageId),
      );
  }
  const lastMessage = state.messages[state.messages.length - 1];
  return lastMessage?.role === 'assistant' ? lastMessage : undefined;
}

/** The message a stream event belongs to, started here when it's the first one. */
export function streamTarget(state: AgentState, messageId?: string) {
  const existing = findAssistantMessageForStream(state, messageId);
  if (existing) return existing;
  appendAssistantMessage(state, {
    eventName: AgentMessageKind.text,
    text: '',
    parts: [],
    runId: state.currentRunId ?? undefined,
    streamMessageId: messageId,
  });
  return state.messages[state.messages.length - 1];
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

export function updateToolPart(state: AgentState, incoming: MessagePart, messageId?: string) {
  // A provider may send the tool name before its call ID. Match that pending
  // entry when the completed event arrives, then keep its original position.
  const candidates = state.messages.filter(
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

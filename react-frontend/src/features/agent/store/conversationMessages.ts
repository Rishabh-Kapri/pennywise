import type { AgentChatMessage, ConversationMessage, MessageContent, MessagePart } from '../types/agent.types';

function isRecord(value: unknown): value is Record<string, unknown> {
  return Boolean(value) && typeof value === 'object' && !Array.isArray(value);
}

function isMessagePart(value: unknown): value is MessagePart {
  return isRecord(value) && typeof value.type === 'string';
}

function isMessageContent(value: unknown): value is MessageContent {
  return isRecord(value) && Array.isArray(value.parts);
}

function normalizeMessageParts(content: ConversationMessage['content']): MessagePart[] {
  if (!content) return [];
  if (typeof content === 'string') {
    try {
      return normalizeMessageParts(JSON.parse(content) as ConversationMessage['content']);
    } catch {
      return [{ type: 'TEXT', content }];
    }
  }
  return (Array.isArray(content) ? content : [content]).flatMap((item) => {
    if (isMessagePart(item)) return [item];
    return isMessageContent(item) ? (item.parts ?? []) : [];
  });
}

function textFromMessageParts(parts: MessagePart[]) {
  return parts
    .filter((part) => part.type.toUpperCase() === 'TEXT')
    .map((part) => [part.content, part.result].find((text) => typeof text === 'string'))
    .filter(Boolean)
    .join('\n\n');
}

function mergeMessageParts(existingParts: MessagePart[] = [], newParts: MessagePart[] = []) {
  const mergedParts = [...existingParts];
  for (const part of newParts) {
    const existingIndex = part.id ? mergedParts.findIndex((existingPart) => existingPart.id === part.id) : -1;
    if (existingIndex >= 0) mergedParts[existingIndex] = part;
    else mergedParts.push(part);
  }
  return mergedParts;
}

function mergeMessageText(existingText: string, newText: string) {
  if (!newText.trim()) return existingText;
  return existingText.trim() ? `${existingText}\n\n${newText}` : newText;
}

/** The stored conversation as chat messages: rows with one id are parts of one message. */
export function chatMessagesFromConversationMessages(messages: ConversationMessage[]) {
  const groupedMessages = new Map<string, AgentChatMessage>();

  for (const message of messages) {
    const parts = normalizeMessageParts(message.content);
    const text = parts.length > 0 ? textFromMessageParts(parts) : (message.text ?? '');
    const existingMessage = groupedMessages.get(message.id);

    if (existingMessage) {
      existingMessage.text = mergeMessageText(existingMessage.text, text);
      existingMessage.parts = mergeMessageParts(existingMessage.parts, parts);
      existingMessage.runId = existingMessage.runId ?? message.runId;
      existingMessage.streamMessageId = existingMessage.streamMessageId ?? message.id;
      continue;
    }

    groupedMessages.set(message.id, {
      id: message.id,
      role: message.role?.toUpperCase() === 'USER' ? 'user' : 'assistant',
      text,
      parts: parts.length > 0 ? parts : undefined,
      runId: message.runId,
      streamMessageId: message.id,
    });
  }

  return [...groupedMessages.values()].filter((message) => message.text.trim() || message.parts?.length);
}

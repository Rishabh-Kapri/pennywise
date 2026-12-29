import { AGENT_ERROR_EVENT } from '../agentEvents';
import type { AgentChatMessage, ChatRun, ConversationMessage, MessageContent, MessagePart } from '../types';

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
  if (!content) {
    return [];
  }

  if (typeof content === 'string') {
    try {
      return normalizeMessageParts(JSON.parse(content) as ConversationMessage['content']);
    } catch {
      return [{ type: 'TEXT', content }];
    }
  }

  if (Array.isArray(content)) {
    return content.flatMap((item) => {
      if (isMessagePart(item)) {
        return [item];
      }
      if (isMessageContent(item)) {
        return item.parts ?? [];
      }
      return [];
    });
  }

  if (isMessagePart(content)) {
    return [content];
  }
  if (isMessageContent(content)) {
    return content.parts ?? [];
  }
  return [];
}

function chatRoleFromConversationRole(role?: string) {
  return role?.toUpperCase() === 'USER' ? 'user' : 'assistant';
}

export function messagePartText(part: MessagePart) {
  if (typeof part.content === 'string') {
    return part.content;
  }
  if (typeof part.result === 'string') {
    return part.result;
  }
  return '';
}

function textFromMessageParts(parts: MessagePart[]) {
  return parts
    .map((part) => (part.type.toUpperCase() === 'TEXT' ? messagePartText(part) : ''))
    .filter(Boolean)
    .join('\n\n');
}

export function mergeMessageParts(existingParts: MessagePart[] = [], newParts: MessagePart[] = []) {
  const mergedParts = [...existingParts];
  for (const part of newParts) {
    const existingIndex = part.id ? mergedParts.findIndex((existingPart) => existingPart.id === part.id) : -1;
    if (existingIndex >= 0) {
      mergedParts[existingIndex] = part;
    } else {
      mergedParts.push(part);
    }
  }
  return mergedParts;
}

/** A message's parts, with text that came before the first of them as one. */
export function orderedParts({ text, parts }: Pick<AgentChatMessage, 'text' | 'parts'>): MessagePart[] {
  return parts?.length || !text ? (parts ?? []) : [{ type: 'TEXT', content: text }];
}

/** Adds streamed words to the last part when it is of the same kind, else starts one. */
export function appendStreamed(parts: MessagePart[], type: 'TEXT' | 'REASONING', text: string): MessagePart[] {
  const last = parts[parts.length - 1];
  return last?.type.toUpperCase() === type
    ? [...parts.slice(0, -1), { ...last, content: `${last.content ?? ''}${text}` }]
    : [...parts, { type, content: text }];
}

function mergeMessageText(existingText: string, newText: string) {
  if (!newText.trim()) {
    return existingText;
  }
  if (!existingText.trim()) {
    return newText;
  }
  return `${existingText}\n\n${newText}`;
}

export function chatMessagesFromConversationMessages(messages: ConversationMessage[]) {
  const groupedMessages = new Map<string, AgentChatMessage>();

  for (const message of messages) {
    const parts = normalizeMessageParts(message.content);
    const text = parts.length > 0 ? textFromMessageParts(parts) : message.text ?? '';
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
      role: chatRoleFromConversationRole(message.role),
      text,
      parts: parts.length > 0 ? parts : undefined,
      runId: message.runId,
      streamMessageId: message.id
    });
  }

  return Array.from(groupedMessages.values()).filter(
    (chatMessage) => chatMessage.text.trim() !== '' || (chatMessage.parts?.length ?? 0) > 0
  );
}

/**
 * A chat's saved messages. While its last answer is still coming, the question
 * and what was streamed stay as shown; so does an error, which is never saved.
 */
export function withUnsaved(saved: AgentChatMessage[], shown: AgentChatMessage[], run?: ChatRun) {
  const last = shown[shown.length - 1];
  const failed = last?.eventName === AGENT_ERROR_EVENT;
  if (!failed && !run?.isActive) return saved;
  const runId = failed ? last.runId : run?.id;
  if (!failed && runId && saved.some((message) => message.role === 'assistant' && message.runId === runId)) return saved;
  const asked = shown.map((message) => message.role).lastIndexOf('user');
  if (asked < 0) return saved;
  return [...saved.filter((message) => !runId || message.runId !== runId), ...shown.slice(asked)];
}

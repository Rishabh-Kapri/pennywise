import { AGENT_ERROR_EVENT } from '../agent/agentEvents';
import {
  appendAgentEvent,
  appendAgentMessagePart,
  appendAgentReasoningDelta,
  appendAgentTextDelta,
  updateAgentConversationTitle
} from '../agent/store/agentSlice';
import type { AgentEventMessageData, MessagePart } from '../agent/types';

const AGENT_CHAT_STREAM_EVENT = 'pennywise::agent::chat::stream';
const AGENT_CHAT_SUBSCRIBE_EVENT = 'pennywise::agent::chat::subscribe';
const ERROR_FALLBACK_TEXT = 'Penny ran into an error while responding. Please try again.';

export type WebSocketMessage = {
  eventName: string;
  budgetId: string;
  userId?: string;
  streamId?: string;
  roomId?: string;
  data?: unknown;
};

type WebSocketSubscriptionMessage = {
  eventName: typeof AGENT_CHAT_SUBSCRIBE_EVENT;
  budgetId: string;
  userId: string;
  roomId: string;
  data: {
    kind: 'agent-stream';
    streamId: string;
    budgetId: string;
    userId: string;
    roomId: string;
  };
};

export function getAgentRoomId(budgetId: string, userId: string, streamId: string) {
  return `${budgetId}:${userId}:chat/${streamId}`;
}

export function buildAgentRoomSubscription(
  budgetId: string,
  userId: string,
  streamId: string
): WebSocketSubscriptionMessage {
  const roomId = getAgentRoomId(budgetId, userId, streamId);

  return {
    eventName: AGENT_CHAT_SUBSCRIBE_EVENT,
    budgetId,
    userId,
    roomId,
    data: {
      kind: 'agent-stream',
      streamId,
      budgetId,
      userId,
      roomId
    }
  };
}

function parseRecordData(data: unknown): Record<string, unknown> | null {
  if (typeof data === 'string') {
    try {
      const parsed = JSON.parse(data) as unknown;
      return parseRecordData(parsed);
    } catch {
      return null;
    }
  }

  if (data && typeof data === 'object' && !Array.isArray(data)) {
    return data as Record<string, unknown>;
  }

  return null;
}

function valueFromData(data: unknown, key: string) {
  const record = parseRecordData(data);
  if (!record || !(key in record)) {
    return undefined;
  }

  const value = record[key];
  return typeof value === 'string' ? value : undefined;
}

export function messageMatchesAgentRoom(
  message: WebSocketMessage,
  budgetId: string,
  userId?: string,
  streamId?: string | null
) {
  if (message.budgetId !== budgetId || !streamId) {
    return false;
  }

  const messageUserId = message.userId ?? valueFromData(message.data, 'userId');
  if (userId && messageUserId && messageUserId !== userId) {
    return false;
  }

  const messageStreamId = message.streamId ?? valueFromData(message.data, 'streamId');
  const messageRoomId = message.roomId ?? valueFromData(message.data, 'roomId');
  const expectedRoomId = userId ? getAgentRoomId(budgetId, userId, streamId) : undefined;

  if (messageStreamId && messageStreamId !== streamId) {
    return false;
  }

  if (expectedRoomId && messageRoomId && messageRoomId !== expectedRoomId) {
    return false;
  }

  return true;
}

function parseAgentStreamData(data: unknown) {
  const record = parseRecordData(data);
  return record ? (record as AgentEventMessageData) : null;
}

function agentStreamMessageId(data: AgentEventMessageData | null) {
  if (!data) {
    return undefined;
  }

  const fallbackMessageId = (data as { messageId?: unknown }).messageId;
  if (typeof data.id === 'string' && data.id) {
    return data.id;
  }
  if (typeof fallbackMessageId === 'string' && fallbackMessageId) {
    return fallbackMessageId;
  }
  return undefined;
}

function streamToolMessage(value: unknown) {
  return value && typeof value === 'object' ? (value as Record<string, unknown>) : {};
}

function toolCallStartPart(message: unknown): MessagePart {
  const toolMessage = streamToolMessage(message);
  return {
    type: 'TOOL_CALL',
    id: typeof toolMessage.id === 'string' ? toolMessage.id : undefined,
    displayName: typeof toolMessage.displayName === 'string' ? toolMessage.displayName : 'Using tool'
  };
}

/** The conversation a room id (`<budget>:<user>:chat/<conversation>`) belongs to. */
const conversationIdFromRoom = (roomId?: string) => roomId?.split(':chat/')[1];

/** What a message from the agent's room does to the chat, if anything. An event this app doesn't know is not something to read out. */
export function agentAction(message: WebSocketMessage) {
  const parsedData = parseAgentStreamData(message.data);
  const streaming = message.eventName === AGENT_CHAT_STREAM_EVENT;
  const streamMessageId = agentStreamMessageId(parsedData);

  if (streaming && parsedData?.type === 'text_delta') {
    const text = typeof parsedData.message === 'string' ? parsedData.message : '';
    return appendAgentTextDelta({ text, messageId: streamMessageId });
  }

  if (streaming && parsedData?.type === 'tool_call_start') {
    return appendAgentMessagePart({
      messageId: streamMessageId,
      part: toolCallStartPart(parsedData.message)
    });
  }

  if (
    streaming &&
    parsedData?.type === 'tool_call' &&
    parsedData.message &&
    typeof parsedData.message === 'object'
  ) {
    const toolMessage = streamToolMessage(parsedData.message);
    return appendAgentMessagePart({
      messageId: streamMessageId,
      part: {
        type: 'TOOL_CALL',
        id: typeof toolMessage.id === 'string' ? toolMessage.id : undefined,
        displayName: typeof toolMessage.displayName === 'string' ? toolMessage.displayName : undefined,
        summary: typeof toolMessage.summary === 'string' ? toolMessage.summary : undefined,
        result: toolMessage.result
      }
    });
  }

  if (!streaming || !parsedData) return null;
  const text = typeof parsedData.message === 'string' ? parsedData.message : '';

  switch (parsedData.type) {
    case 'reasoning_delta':
      return appendAgentReasoningDelta({ text, messageId: streamMessageId });
    case 'title_update': {
      const conversationId = conversationIdFromRoom(message.roomId) ?? message.streamId;
      return conversationId && text ? updateAgentConversationTitle({ conversationId, title: text }) : null;
    }
    case 'error':
      return appendAgentEvent({ eventName: AGENT_ERROR_EVENT, text: text.trim() || ERROR_FALLBACK_TEXT });
    case 'run_cancelled':
      return appendAgentEvent({ eventName: 'agent::chat::message', text: 'This answer was stopped.' });
    default:
      return null;
  }
}

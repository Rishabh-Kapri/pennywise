import { AGENT_ERROR_EVENT, AGENT_MESSAGE_EVENT, STOPPED_TEXT } from '../agent/agentEvents';
import {
  appendAgentMessagePart,
  appendAgentReasoningDelta,
  appendAgentTextDelta,
  endAgentRun,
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

/** Whether a message is about one of the user's own chats in this budget. */
export function isOwnAgentMessage(message: WebSocketMessage, budgetId: string, userId?: string) {
  return Boolean(userId) && message.roomId?.startsWith(getAgentRoomId(budgetId, userId ?? '', '')) === true;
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
    displayName: typeof toolMessage.displayName === 'string' ? toolMessage.displayName : 'Using tool',
    isPending: true
  };
}

/** The conversation a room id (`<budget>:<user>:chat/<conversation>`) belongs to. */
const conversationIdFromRoom = (roomId?: string) => roomId?.split(':chat/')[1];

/** What a message about a chat does to it, if anything. An event this app doesn't know is not something to read out. */
export function agentAction(message: WebSocketMessage) {
  const parsedData = parseAgentStreamData(message.data);
  const conversationId = conversationIdFromRoom(message.roomId);
  if (message.eventName !== AGENT_CHAT_STREAM_EVENT || !parsedData || !conversationId) return null;

  const target = { conversationId, messageId: agentStreamMessageId(parsedData), runId: parsedData.runId };
  const text = typeof parsedData.message === 'string' ? parsedData.message : '';

  switch (parsedData.type) {
    case 'text_delta':
      return appendAgentTextDelta({ ...target, text });
    case 'reasoning_delta':
      return appendAgentReasoningDelta({ ...target, text });
    case 'tool_call_start':
      return appendAgentMessagePart({ ...target, part: toolCallStartPart(parsedData.message) });
    case 'tool_call': {
      if (!parsedData.message || typeof parsedData.message !== 'object') return null;
      const toolMessage = streamToolMessage(parsedData.message);
      return appendAgentMessagePart({
        ...target,
        part: {
          type: 'TOOL_CALL',
          id: typeof toolMessage.id === 'string' ? toolMessage.id : undefined,
          displayName: typeof toolMessage.displayName === 'string' ? toolMessage.displayName : undefined,
          summary: typeof toolMessage.summary === 'string' ? toolMessage.summary : undefined,
          result: toolMessage.result,
          isPending: false
        }
      });
    }
    case 'note':
      return text ? appendAgentMessagePart({ ...target, part: { type: 'NOTE', content: text } }) : null;
    case 'title_update':
      return text ? updateAgentConversationTitle({ conversationId, title: text }) : null;
    case 'run_completed':
      return endAgentRun(target);
    case 'run_cancelled':
      return endAgentRun({ ...target, eventName: AGENT_MESSAGE_EVENT, text: STOPPED_TEXT });
    case 'error':
      return endAgentRun({ ...target, eventName: AGENT_ERROR_EVENT, text: text.trim() || ERROR_FALLBACK_TEXT });
    default:
      return null;
  }
}

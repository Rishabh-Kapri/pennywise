import type { WebSocketMessage } from '@/features/websocket/events';

/**
 * The agent chat's side of the websocket: event names (mirroring
 * `backend/shared/model/agent.go`), its rooms, and delivery of stream
 * messages from `WebSocketProvider` to `AgentChat`.
 */

export const AGENT_SUBSCRIBE_EVENT = 'pennywise::agent::chat::subscribe';
export const AGENT_STREAM_EVENT = 'pennywise::agent::chat::stream';

/** What kind of entry a chat message is, as stored in `agentSlice`. */
export const AgentMessageKind = {
  text: 'agent::chat::text_delta',
  message: 'agent::chat::message',
  loading: 'agent::chat::loading',
  error: 'agent::chat::error',
} as const;

export interface AgentRoomSubscription {
  eventName: typeof AGENT_SUBSCRIBE_EVENT;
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
}

/** The conversation a room id (`<budget>:<user>:chat/<conversation>`) belongs to. */
export function conversationIdFromRoom(roomId: string | undefined): string | undefined {
  return roomId?.includes(':chat/') ? roomId.split(':chat/')[1] : undefined;
}

type AgentMessageListener = (message: WebSocketMessage) => void;
const listeners = new Set<AgentMessageListener>();

/** Called by the websocket for every message about one of the user's chats. */
export function publishAgentMessage(message: WebSocketMessage) {
  for (const listener of listeners) listener(message);
}

/** Listens for agent messages; returns the unsubscribe. */
export function subscribeAgentMessages(listener: AgentMessageListener): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function agentRoomId(budgetId: string, userId: string, streamId: string) {
  return `${budgetId}:${userId}:chat/${streamId}`;
}

export function agentRoomSubscription(budgetId: string, userId: string, streamId: string): AgentRoomSubscription {
  const roomId = agentRoomId(budgetId, userId, streamId);

  return {
    eventName: AGENT_SUBSCRIBE_EVENT,
    budgetId,
    userId,
    roomId,
    data: {
      kind: 'agent-stream',
      streamId,
      budgetId,
      userId,
      roomId,
    },
  };
}

/** Whether a message is about one of the user's own chats in this budget. */
export function isOwnAgentMessage(message: WebSocketMessage, budgetId: string, userId?: string) {
  return Boolean(userId) && message.roomId?.startsWith(`${budgetId}:${userId}:chat/`) === true;
}

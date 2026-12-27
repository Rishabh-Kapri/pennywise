import type { WebSocketMessage } from '@/features/websocket/events';
import { AGENT_STREAM_EVENT } from './protocol';
import type { AgentEventMessageData, MessagePart } from './types/agent.types';

/** Reads what the agent's websocket messages carry. */

function parseStreamData(data: unknown): AgentEventMessageData | null {
  if (typeof data === 'string') {
    try {
      const parsed = JSON.parse(data) as unknown;
      if (typeof parsed === 'string') return parseStreamData(parsed);
      return parsed && typeof parsed === 'object' ? (parsed as AgentEventMessageData) : null;
    } catch {
      return null;
    }
  }
  return data && typeof data === 'object' ? (data as AgentEventMessageData) : null;
}

const textOrUndefined = (value: unknown) => (typeof value === 'string' ? value : undefined);

export interface StreamChunk {
  /** The chunk type, e.g. `text_delta`. Absent on events other than the stream's. */
  type?: string;
  runId?: string;
  messageId?: string;
  message: unknown;
  /** `message` when it's text, else empty. */
  text: string;
}

export function readChunk({ eventName, data }: WebSocketMessage): StreamChunk {
  const parsed = parseStreamData(data);
  const fallbackId = (parsed as { messageId?: unknown } | null)?.messageId;
  return {
    type: eventName === AGENT_STREAM_EVENT ? parsed?.type : undefined,
    runId: textOrUndefined(parsed?.runId),
    messageId: textOrUndefined(parsed?.id) || textOrUndefined(fallbackId) || undefined,
    message: parsed?.message,
    text: textOrUndefined(parsed?.message) ?? '',
  };
}

/** An event with no handling of its own, as text. */
export function eventText(data: unknown): string {
  const parsed = parseStreamData(data);
  if (!parsed) return typeof data === 'string' ? data : '';

  const payload = parsed as Record<string, unknown>;
  const value = payload.message ?? payload.text ?? payload.delta ?? payload.content;
  return typeof value === 'string' ? value : JSON.stringify(parsed);
}

/** The tool a `tool_call_start` or `tool_call` chunk is about. */
export function toolPart(message: unknown, status: 'pending' | 'completed'): MessagePart {
  const tool = message && typeof message === 'object' ? (message as Record<string, unknown>) : {};
  const part = {
    type: 'TOOL_CALL',
    id: textOrUndefined(tool.id),
    name: textOrUndefined(tool.name),
    displayName: textOrUndefined(tool.displayName),
    status,
  };
  if (status === 'pending') return { ...part, displayName: part.displayName ?? 'Using tool' };
  return { ...part, summary: textOrUndefined(tool.summary), result: tool.result };
}

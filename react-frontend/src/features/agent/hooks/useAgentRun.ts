import { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import type { WebSocketMessage } from '@/features/websocket/events';
import { LoadingState } from '@/utils';
import { apiClient, ApiError } from '@/utils/api';
import { AgentMessageKind, conversationIdFromRoom, subscribeAgentMessages } from '../protocol';
import {
  appendAgentEvent,
  appendAgentMessagePart,
  appendAgentReasoningDelta,
  createAgentRun,
  fetchAgentConversationMessages,
  selectAgentCreateRunLoading,
  selectAgentMessages,
  selectCurrentAgentConversationId,
  updateAgentConversationTitle,
} from '../store/agentSlice';
import { eventText, readChunk, toolPart } from '../stream';
import { useTypedText } from './useTypedText';

const MISSING_RUN_ID = '00000000-0000-0000-0000-000000000000';
const terminalPhase = (status: string) =>
  status === 'COMPLETED' ? 'Finished' : status === 'FAILED' ? 'Failed' : status === 'CANCELLED' ? 'Stopped' : null;

const ERROR_FALLBACK_TEXT = 'Penny ran into an error while responding. Please try again.';

/**
 * One question and its answer: sends it, follows the stream into the chat, and
 * stops it. `onTitle` gets the title the agent gives the chat, and must be stable.
 */
export function useAgentRun(onTitle: (title: string) => void) {
  const dispatch = useAppDispatch();
  const conversationId = useAppSelector(selectCurrentAgentConversationId);
  const createRunLoading = useAppSelector(selectAgentCreateRunLoading);
  const messages = useAppSelector(selectAgentMessages);
  const { type: typeText, flush, clear } = useTypedText();
  const [isAwaiting, setIsAwaiting] = useState(false);
  const [isActive, setIsActive] = useState(false);
  const [runId, setRunId] = useState<string | null>(null);
  const [isCancelling, setIsCancelling] = useState(false);
  const [phase, setPhase] = useState('Working');
  const [finishedCount, setFinishedCount] = useState(0);
  const isSending = createRunLoading === LoadingState.PENDING || isActive;

  // A new run's id arrives after streaming may have started. Keep the
  // subscription and its buffered text across both id changes.
  const current = useRef({ isActive, runId, conversationId });
  useLayoutEffect(() => {
    current.current = { isActive, runId, conversationId };
  }, [isActive, runId, conversationId]);

  const end = useCallback((finalPhase: string) => {
    flush();
    current.current.isActive = false;
    setIsAwaiting(false);
    setIsActive(false);
    setRunId(null);
    setPhase(finalPhase);
    setFinishedCount((count) => count + 1);
  }, [flush]);

  useEffect(() => {
    const handleMessage = (message: WebSocketMessage) => {
      const chunk = readChunk(message);
      const active = current.current;
      if (chunk.runId && chunk.type !== 'title_update' &&
        (!active.isActive || (active.runId && active.runId !== chunk.runId))) return;
      if (chunk.type === 'text_delta') {
        setPhase('Writing answer');
        typeText(chunk.text, chunk.messageId);
        return;
      }
      if (chunk.type === 'title_update') {
        const title = chunk.message as string;
        onTitle(title);
        const titledId = conversationIdFromRoom(message.roomId) ?? message.streamId ?? active.conversationId;
        if (titledId) dispatch(updateAgentConversationTitle({ conversationId: titledId, title }));
        return;
      }

      flush();
      if (chunk.type === 'reasoning_delta') {
        setPhase('Reasoning');
        dispatch(appendAgentReasoningDelta({ messageId: chunk.messageId, text: chunk.text }));
      } else if (chunk.type === 'tool_call_start') {
        const part = toolPart(chunk.message, 'pending');
        setPhase(`Using ${part.name ?? 'tool'}`);
        dispatch(appendAgentMessagePart({ messageId: chunk.messageId, part }));
      } else if (chunk.type === 'tool_call' && chunk.message && typeof chunk.message === 'object') {
        setPhase('Working');
        dispatch(appendAgentMessagePart({ messageId: chunk.messageId, part: toolPart(chunk.message, 'completed') }));
      } else if (chunk.type === 'error') {
        end('Failed');
        const text = chunk.text.trim() ? chunk.text : ERROR_FALLBACK_TEXT;
        dispatch(appendAgentEvent({ eventName: AgentMessageKind.error, text }));
      } else if (chunk.type === 'run_completed' || chunk.type === 'run_cancelled') {
        end(chunk.type === 'run_cancelled' ? 'Stopped' : 'Finished');
      } else {
        dispatch(appendAgentEvent({ eventName: message.eventName, text: eventText(message.data) }));
      }
    };

    const unsubscribe = subscribeAgentMessages(handleMessage);
    return () => {
      unsubscribe();
      clear();
    };
  }, [dispatch, flush, clear, typeText, onTitle, end]);

  const lastMessage = messages[messages.length - 1];
  useEffect(() => {
    if (!isAwaiting) return;
    const answered =
      lastMessage?.role === 'assistant' &&
      (lastMessage.text.trim() ||
        (lastMessage.parts?.length ?? 0) > 0 ||
        lastMessage.eventName === AgentMessageKind.error);
    if (createRunLoading === LoadingState.ERROR || answered) setIsAwaiting(false);
  }, [createRunLoading, isAwaiting, lastMessage]);

  const send = async (message: string) => {
    current.current = { isActive: true, runId: null, conversationId };
    setIsAwaiting(true);
    setIsActive(true);
    setRunId(null);
    setPhase('Working');
    try {
      const run = await dispatch(
        createAgentRun({ message, conversationId: conversationId ?? undefined }),
      ).unwrap();
      if (!current.current.isActive) return;
      const terminal = terminalPhase(run.status);
      if (terminal) end(terminal);
      else setRunId(run.id);
    } catch {
      end('Failed');
    }
  };

  // Recover a lost terminal event from the durable run after a disconnect.
  useEffect(() => {
    if (!runId || runId === MISSING_RUN_ID) return;
    let ended = false;
    let timer: number;
    const check = async () => {
      try {
        const run = await apiClient.get<{ status: string; conversationId?: string }>(`agent/runs/${runId}`);
        if (ended || !current.current.isActive) return;
        const terminal = terminalPhase(run.status);
        if (terminal) {
          end(terminal);
          if (run.conversationId) dispatch(fetchAgentConversationMessages(run.conversationId));
          return;
        }
      } catch (error) {
        if (!ended && error instanceof ApiError && [403, 404].includes(error.status)) {
          end('This answer is no longer available.');
          return;
        }
        // Retry after the connection returns.
      }
      if (!ended) timer = window.setTimeout(check, 5000);
    };
    timer = window.setTimeout(check, 5000);
    return () => {
      ended = true;
      window.clearTimeout(timer);
    };
  }, [runId, dispatch, end]);

  const cancel = async () => {
    if (!runId || isCancelling) return;
    if (runId === MISSING_RUN_ID) {
      end('The server returned no run ID. Stop is unavailable.');
      return;
    }
    setIsCancelling(true);
    try {
      const run = await apiClient.post<{ status: string }>(`agent/runs/${runId}/cancel`, {});
      if (current.current.isActive && current.current.runId === runId) end(terminalPhase(run.status) ?? 'Stopped');
    } catch {
      if (current.current.isActive && current.current.runId === runId) setPhase('Could not stop run');
    } finally {
      setIsCancelling(false);
    }
  };

  const stopWaiting = useCallback(() => setIsAwaiting(false), []);

  /** Leaves the last run behind, before another chat opens. */
  const reset = () => {
    flush();
    setIsAwaiting(false);
    setPhase('');
  };

  return {
    phase,
    isSending,
    /** Waiting for the first word of an answer. */
    isThinking: isAwaiting && lastMessage?.role === 'user',
    canCancel: isActive && runId !== null,
    isCancelling,
    /** Goes up when an answer finishes. */
    finishedCount,
    send,
    cancel,
    flush,
    stopWaiting,
    reset,
  };
}

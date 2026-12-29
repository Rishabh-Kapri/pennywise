import { useCallback, useEffect, useState } from 'react';
import { useStore } from 'react-redux';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import type { RootState } from '@/app/store';
import type { WebSocketMessage } from '@/features/websocket/events';
import { LoadingState } from '@/utils';
import { apiClient, ApiError } from '@/utils/api';
import { AgentMessageKind, conversationIdFromRoom, subscribeAgentMessages } from '../protocol';
import {
  appendAgentEvent,
  appendAgentMessagePart,
  appendAgentReasoningDelta,
  appendAgentTextDelta,
  createAgentRun,
  endAgentRun,
  fetchAgentConversationMessages,
  selectAgentCreateRunLoading,
  selectAgentMessages,
  selectAgentRuns,
  selectCurrentAgentConversationId,
  setAgentRunPhase,
  updateAgentConversationTitle,
} from '../store/agentSlice';
import { eventText, readChunk, toolPart } from '../stream';
import { useTypedText } from './useTypedText';

const MISSING_RUN_ID = '00000000-0000-0000-0000-000000000000';
const CHECK_INTERVAL_MS = 5000;
const terminalPhase = (status: string) =>
  status === 'COMPLETED' ? 'Finished' : status === 'FAILED' ? 'Failed' : status === 'CANCELLED' ? 'Stopped' : null;

const ERROR_FALLBACK_TEXT = 'Penny ran into an error while responding. Please try again.';

/**
 * Questions and their answers: sends one from the open chat, follows every
 * answer into the chat it was asked in, and stops the open chat's.
 */
export function useAgentRun() {
  const dispatch = useAppDispatch();
  const store = useStore<RootState>();
  const conversationId = useAppSelector(selectCurrentAgentConversationId);
  const createRunLoading = useAppSelector(selectAgentCreateRunLoading);
  const messages = useAppSelector(selectAgentMessages);
  const runs = useAppSelector(selectAgentRuns);
  const { type: typeText, flush, clear } = useTypedText();
  const [cancelling, setCancelling] = useState<string | null>(null);

  const run = conversationId ? runs[conversationId] : undefined;
  // Until the server answers, a new chat has no id to file the question under.
  const isStarting = createRunLoading === LoadingState.PENDING;
  const isSending = isStarting || Boolean(run?.isActive);
  const phase = run?.phase ?? (isStarting ? 'Working' : createRunLoading === LoadingState.ERROR ? 'Failed' : '');

  const end = useCallback(
    (chatId: string, finalPhase: string) => {
      if (chatId === store.getState().agent.currentConversationId) flush();
      dispatch(endAgentRun({ conversationId: chatId, phase: finalPhase }));
    },
    [dispatch, flush, store],
  );

  useEffect(() => {
    const handleMessage = (message: WebSocketMessage) => {
      const chunk = readChunk(message);
      const chatId = conversationIdFromRoom(message.roomId);
      if (!chatId) return;
      if (chunk.type === 'title_update') {
        dispatch(updateAgentConversationTitle({ conversationId: chatId, title: chunk.message as string }));
        return;
      }

      const { runs: current, currentConversationId } = store.getState().agent;
      const active = current[chatId];
      if (chunk.runId && (!active?.isActive || (active.id && active.id !== chunk.runId))) return;
      const isOpen = chatId === currentConversationId;
      const target = { conversationId: chatId, messageId: chunk.messageId, runId: chunk.runId };
      const setPhase = (next: string) => {
        if (active && active.phase !== next) dispatch(setAgentRunPhase({ conversationId: chatId, phase: next }));
      };

      if (chunk.type === 'text_delta') {
        setPhase('Writing answer');
        // Nobody sees another chat being typed.
        if (isOpen) typeText(chunk.text, target);
        else dispatch(appendAgentTextDelta({ ...target, text: chunk.text }));
        return;
      }

      if (isOpen) flush();
      if (chunk.type === 'reasoning_delta') {
        setPhase('Reasoning');
        dispatch(appendAgentReasoningDelta({ ...target, text: chunk.text }));
      } else if (chunk.type === 'tool_call_start') {
        const part = toolPart(chunk.message, 'pending');
        setPhase(`Using ${part.name ?? 'tool'}`);
        dispatch(appendAgentMessagePart({ ...target, part }));
      } else if (chunk.type === 'tool_call' && chunk.message && typeof chunk.message === 'object') {
        setPhase('Working');
        dispatch(appendAgentMessagePart({ ...target, part: toolPart(chunk.message, 'completed') }));
      } else if (chunk.type === 'error') {
        end(chatId, 'Failed');
        const text = chunk.text.trim() ? chunk.text : ERROR_FALLBACK_TEXT;
        dispatch(appendAgentEvent({ ...target, eventName: AgentMessageKind.error, text }));
      } else if (chunk.type === 'run_completed' || chunk.type === 'run_cancelled') {
        end(chatId, chunk.type === 'run_cancelled' ? 'Stopped' : 'Finished');
      } else {
        dispatch(appendAgentEvent({ ...target, eventName: message.eventName, text: eventText(message.data) }));
      }
    };

    const unsubscribe = subscribeAgentMessages(handleMessage);
    return () => {
      unsubscribe();
      clear();
    };
  }, [dispatch, store, flush, clear, typeText, end]);

  const send = (message: string) =>
    void dispatch(createAgentRun({ message, conversationId: conversationId ?? undefined }));

  // Recover lost terminal events from the durable runs after a disconnect.
  const activeChats = Object.keys(runs)
    .filter((id) => runs[id].isActive && runs[id].id && runs[id].id !== MISSING_RUN_ID)
    .join();
  useEffect(() => {
    if (!activeChats) return;
    let ended = false;
    let timer: number;
    const check = async (chatId: string) => {
      const checked = store.getState().agent.runs[chatId];
      const isCurrent = () => {
        const now = store.getState().agent.runs[chatId];
        return !ended && now?.isActive && now.id === checked?.id;
      };
      if (!isCurrent()) return;
      try {
        const { status } = await apiClient.get<{ status: string }>(`agent/runs/${checked.id}`);
        const terminal = terminalPhase(status);
        if (!terminal || !isCurrent()) return;
        end(chatId, terminal);
        dispatch(fetchAgentConversationMessages(chatId));
      } catch (error) {
        // Anything else is retried after the connection returns.
        if (isCurrent() && error instanceof ApiError && [403, 404].includes(error.status)) {
          end(chatId, 'This answer is no longer available.');
        }
      }
    };
    const checkAll = async () => {
      await Promise.all(activeChats.split(',').map(check));
      if (!ended) timer = window.setTimeout(checkAll, CHECK_INTERVAL_MS);
    };
    timer = window.setTimeout(checkAll, CHECK_INTERVAL_MS);
    return () => {
      ended = true;
      window.clearTimeout(timer);
    };
  }, [activeChats, dispatch, end, store]);

  const cancel = async () => {
    if (!conversationId || !run?.isActive || !run.id || cancelling === run.id) return;
    const { id } = run;
    if (id === MISSING_RUN_ID) {
      end(conversationId, 'The server returned no run ID. Stop is unavailable.');
      return;
    }
    const isCurrent = () => {
      const now = store.getState().agent.runs[conversationId];
      return now?.isActive && now.id === id;
    };
    setCancelling(id);
    try {
      const { status } = await apiClient.post<{ status: string }>(`agent/runs/${id}/cancel`, {});
      if (isCurrent()) end(conversationId, terminalPhase(status) ?? 'Stopped');
    } catch {
      if (isCurrent()) dispatch(setAgentRunPhase({ conversationId, phase: 'Could not stop run' }));
    } finally {
      setCancelling(null);
    }
  };

  return {
    phase,
    /** A question is on its way to the server, so the chat can't be left yet. */
    isStarting,
    /** The open chat is being answered. */
    isSending,
    /** Waiting for the first word of an answer. */
    isThinking: isSending && messages[messages.length - 1]?.role === 'user',
    canCancel: Boolean(run?.isActive && run.id),
    isCancelling: Boolean(run?.id && cancelling === run.id),
    send,
    cancel,
    flush,
  };
}

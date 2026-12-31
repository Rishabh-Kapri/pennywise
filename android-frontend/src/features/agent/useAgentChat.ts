import { useEffect, useRef, useState } from 'react';
import { AppState } from 'react-native';
import { useAppDispatch, useAppSelector } from '../../app/hooks';
import { apiClient } from '../../utils/api';
import {
  cancelAgentRun,
  clearAgentChat,
  createAgentRun,
  endAgentRun,
  fetchAgentConversationMessages,
  fetchAgentModels,
  listAgentConversations,
  selectAgentChatHistory,
  selectAgentCreateRunLoading,
  selectAgentMessages,
  selectAgentModels,
  selectAgentRuns,
  selectCurrentAgentConversationId,
  selectAgentConversation,
  selectSelectedAgentModelKey,
  setSelectedAgentModel
} from './store/agentSlice';
import { selectSelectedBudget } from '../budget/store/budgetSlice';
import { onLive } from '../websocket/live';
import { AGENT_LOADING_EVENT } from './agentEvents';
import { chosenModel } from './chatModels';

/** Time for the stream's own ending to arrive first. */
const STREAM_GRACE_MS = 1000;

export type Chat = ReturnType<typeof useAgentChat>;

/** The conversation on screen: its messages, its model, and sending to it. */
export function useAgentChat() {
  const dispatch = useAppDispatch();
  const agentMessages = useAppSelector(selectAgentMessages);
  const conversations = useAppSelector(selectAgentChatHistory);
  const createRunLoading = useAppSelector(selectAgentCreateRunLoading);
  const conversationId = useAppSelector(selectCurrentAgentConversationId);
  const models = useAppSelector(selectAgentModels);
  const pickedModel = useAppSelector(selectSelectedAgentModelKey);
  const budgetId = useAppSelector(selectSelectedBudget)?.id;
  const runs = useAppSelector(selectAgentRuns);
  const metadataSyncedConversationRef = useRef<string | null>(null);
  const isSending = createRunLoading === 'pending';
  const isAnswering = isSending || Boolean(conversationId && runs[conversationId]?.isActive);
  const canSend = !isAnswering && Boolean(budgetId);
  const runId = (conversationId && runs[conversationId]?.isActive && runs[conversationId].id) || null;
  const [stoppingRunId, setStoppingRunId] = useState<string | null>(null);
  const lastMessage = agentMessages[agentMessages.length - 1];
  const messages =
    isAnswering && lastMessage?.role === 'user'
      ? [
          ...agentMessages,
          {
            id: 'agent-response-loader',
            role: 'assistant' as const,
            eventName: AGENT_LOADING_EVENT,
            text: ''
          }
        ]
      : agentMessages;
  const conversation = conversationId ? conversations.find((item) => item.id === conversationId) : undefined;
  const model = chosenModel(models ?? [], pickedModel);

  useEffect(() => {
    if (!budgetId) {
      return;
    }

    dispatch(listAgentConversations());
    dispatch(fetchAgentModels());
  }, [dispatch, budgetId]);

  // An opened chat brings back the model it was using, once.
  useEffect(() => {
    if (!conversationId) {
      metadataSyncedConversationRef.current = null;
      return;
    }

    if (metadataSyncedConversationRef.current === conversationId) {
      return;
    }

    const usedModel = conversation?.metadata?.model ?? conversation?.metadata?.defaultModel;
    metadataSyncedConversationRef.current = conversationId;

    if (typeof usedModel === 'string') {
      dispatch(setSelectedAgentModel(usedModel));
    }
  }, [conversationId, dispatch, conversation?.metadata?.defaultModel, conversation?.metadata?.model]);

  // The websocket sleeps with the phone, and the end of an answer can be lost
  // with it. So ask once now, and again when the app or the connection is back
  // or the server says a run ended.
  useEffect(() => {
    if (!conversationId || !runId) return;
    let ended = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const check = async () => {
      try {
        const { status } = await apiClient.get<{ status: string }>(`agent/runs/${runId}`);
        if (ended || !['COMPLETED', 'FAILED', 'CANCELLED'].includes(status)) return;
        dispatch(endAgentRun({ conversationId, runId }));
        dispatch(fetchAgentConversationMessages(conversationId));
      } catch {
        // Asked again when the connection returns.
      }
    };
    const checkSoon = () => {
      clearTimeout(timer);
      timer = setTimeout(() => void check(), STREAM_GRACE_MS);
    };
    const stopListening = onLive((event) => {
      if (event.type === 'synced' || (event.type === 'runEnded' && event.runId === runId)) checkSoon();
    });
    const appState = AppState.addEventListener('change', (state) => {
      if (state === 'active') checkSoon();
    });
    void check();
    return () => {
      ended = true;
      stopListening();
      appState.remove();
      clearTimeout(timer);
    };
  }, [conversationId, dispatch, runId]);

  const stop = async () => {
    if (!conversationId || !runId || stoppingRunId === runId) return;
    setStoppingRunId(runId);
    // If it can't be reached the button comes back, to try again.
    await dispatch(cancelAgentRun({ conversationId, runId }));
    setStoppingRunId(null);
  };

  const send = (message: string) => {
    dispatch(createAgentRun({ message, conversationId: conversationId ?? undefined }));
  };

  const startNew = () => {
    dispatch(clearAgentChat());
  };

  const open = (id: string) => {
    dispatch(selectAgentConversation(id));
    dispatch(fetchAgentConversationMessages(id));
  };

  const selectModel = (key: string) => {
    if (canSend) dispatch(setSelectedAgentModel(key));
  };

  /** Again as the picker opens: one may have just been added in Settings. */
  const refreshModels = () => {
    if (budgetId) dispatch(fetchAgentModels());
  };

  return {
    messages,
    conversations,
    conversation,
    conversationId,
    models,
    model,
    refreshModels,
    hasBudget: Boolean(budgetId),
    isSending,
    isAnswering,
    canStop: Boolean(runId) && stoppingRunId !== runId,
    stop,
    canSend,
    send,
    startNew,
    open,
    selectModel
  };
}

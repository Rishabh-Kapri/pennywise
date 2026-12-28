import { useEffect, useRef, useState } from 'react';
import { useAppDispatch, useAppSelector } from '../../app/hooks';
import {
  clearAgentChat,
  createAgentRun,
  fetchAgentConversationMessages,
  fetchAgentModels,
  listAgentConversations,
  selectAgentChatHistory,
  selectAgentCreateRunLoading,
  selectAgentMessages,
  selectAgentModels,
  selectCurrentAgentConversationId,
  selectAgentConversation,
  selectSelectedAgentModelKey,
  setSelectedAgentModel
} from './store/agentSlice';
import { selectSelectedBudget } from '../budget/store/budgetSlice';
import { AGENT_ERROR_EVENT, AGENT_LOADING_EVENT } from './agentEvents';
import { chosenModel } from './chatModels';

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
  const [isAwaitingReply, setIsAwaitingReply] = useState(false);
  const metadataSyncedConversationRef = useRef<string | null>(null);
  const isSending = createRunLoading === 'pending';
  const canSend = !isSending && Boolean(budgetId);
  const lastMessage = agentMessages[agentMessages.length - 1];
  const messages =
    isAwaitingReply && lastMessage?.role === 'user'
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

  useEffect(() => {
    if (!isAwaitingReply) {
      return;
    }

    if (createRunLoading === 'error') {
      setIsAwaitingReply(false);
      return;
    }

    if (
      lastMessage?.role === 'assistant' &&
      (lastMessage.text.trim() || (lastMessage.parts?.length ?? 0) > 0 || lastMessage.eventName === AGENT_ERROR_EVENT)
    ) {
      setIsAwaitingReply(false);
    }
  }, [createRunLoading, isAwaitingReply, lastMessage]);

  const send = (message: string) => {
    setIsAwaitingReply(true);
    dispatch(createAgentRun({ message, conversationId: conversationId ?? undefined }));
  };

  const startNew = () => {
    setIsAwaitingReply(false);
    dispatch(clearAgentChat());
  };

  const open = (id: string) => {
    setIsAwaitingReply(false);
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
    canSend,
    send,
    startNew,
    open,
    selectModel
  };
}

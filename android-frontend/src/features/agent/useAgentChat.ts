import { useEffect, useRef, useState } from 'react';
import { useAppDispatch, useAppSelector } from '../../app/hooks';
import {
  clearAgentChat,
  createAgentRun,
  fetchAgentConversationMessages,
  listAgentConversations,
  selectAgentChatHistory,
  selectAgentCreateRunLoading,
  selectAgentMessages,
  selectCurrentAgentConversationId,
  selectAgentConversation,
  selectSelectedAgentModelKey,
  setSelectedAgentModel
} from './store/agentSlice';
import { selectSelectedBudget } from '../budget/store/budgetSlice';
import { AGENT_ERROR_EVENT, AGENT_LOADING_EVENT } from './agentEvents';
import { AGENT_MODEL_OPTIONS } from './models';

function modelKeyFromMetadataModel(metadataModel: unknown) {
  if (typeof metadataModel !== 'string') {
    return undefined;
  }

  const [provider, modelName] = metadataModel.split('/');
  if (!provider || !modelName) {
    return undefined;
  }

  return AGENT_MODEL_OPTIONS.find((option) => option.provider === provider && option.modelName === modelName)?.key;
}

export type Chat = ReturnType<typeof useAgentChat>;

/** The conversation on screen: its messages, its model, and sending to it. */
export function useAgentChat() {
  const dispatch = useAppDispatch();
  const agentMessages = useAppSelector(selectAgentMessages);
  const conversations = useAppSelector(selectAgentChatHistory);
  const createRunLoading = useAppSelector(selectAgentCreateRunLoading);
  const conversationId = useAppSelector(selectCurrentAgentConversationId);
  const modelKey = useAppSelector(selectSelectedAgentModelKey);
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
  const model = AGENT_MODEL_OPTIONS.find((option) => option.key === modelKey) ?? AGENT_MODEL_OPTIONS[0];

  useEffect(() => {
    if (!budgetId) {
      return;
    }

    dispatch(listAgentConversations());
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

    const usedModelKey = modelKeyFromMetadataModel(conversation?.metadata?.model ?? conversation?.metadata?.defaultModel);
    metadataSyncedConversationRef.current = conversationId;

    if (usedModelKey && usedModelKey !== modelKey) {
      dispatch(setSelectedAgentModel(usedModelKey));
    }
  }, [conversationId, dispatch, conversation?.metadata?.defaultModel, conversation?.metadata?.model, modelKey]);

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

  return {
    messages,
    conversations,
    conversation,
    conversationId,
    model,
    modelKey,
    hasBudget: Boolean(budgetId),
    isSending,
    canSend,
    send,
    startNew,
    open,
    selectModel
  };
}

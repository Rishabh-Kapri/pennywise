import { createAsyncThunk, createSelector, createSlice, type PayloadAction } from '@reduxjs/toolkit';
import type { RootState } from '../../../app/store';
import { apiClient } from '../../../utils/api';
import { AGENT_ERROR_EVENT, TEXT_DELTA_EVENT } from '../agentEvents';
import type {
  AgentChatHistoryItem,
  AgentChatMessage,
  AgentConversation,
  AgentRun,
  AgentRunCreateRequest,
  AgentState,
  ConversationMessage,
  MessagePart
} from '../types';
import { chosenModel, type AgentModel } from '../chatModels';
import {
  chatTitleFromMessages,
  cloneChatMessages,
  mergeConversationHistory,
  moveConversationToFront,
  syncCurrentChatHistory,
  upsertChatHistory
} from './chatHistory';
import { appendStreamed, chatMessagesFromConversationMessages, mergeMessageParts, orderedParts } from './conversationMessages';

const initialState: AgentState = {
  messages: [],
  chatHistoryById: {},
  chatHistoryOrder: [],
  runsById: {},
  currentRunId: null,
  currentConversationId: null,
  currentStreamId: null,
  models: null,
  selectedModelKey: '',
  createRunLoading: 'idle',
  error: null,
  nextMessageId: 0
};

type CreateAgentRunArgs = Pick<
  AgentRunCreateRequest,
  'message' | 'conversationId' | 'title' | 'modelProvider' | 'modelName' | 'temperature' | 'maxTokens' | 'metadata'
>;

type AppendAgentEventPayload = {
  eventName: string;
  text: string;
};

type AppendAgentTextDeltaPayload = {
  text: string;
  messageId?: string;
};

type AppendAgentMessagePartPayload = {
  part: MessagePart;
  eventName?: string;
  messageId?: string;
};

type ConversationMessagesResponse = ConversationMessage[] | { messages?: ConversationMessage[] };

function nextMessageID(state: AgentState, prefix: string) {
  state.nextMessageId += 1;
  return `${prefix}-${state.nextMessageId}`;
}

function appendAssistantMessage(state: AgentState, message: Omit<AgentChatMessage, 'id' | 'role'>) {
  state.messages.push({
    id: nextMessageID(state, 'agent-message'),
    role: 'assistant',
    ...message
  });
}

function normalizeConversationMessagesResponse(response: ConversationMessagesResponse) {
  return Array.isArray(response) ? response : response.messages ?? [];
}

function lastRunId(messages: AgentChatMessage[]) {
  for (let index = messages.length - 1; index >= 0; index -= 1) {
    const runId = messages[index]?.runId;
    if (runId) {
      return runId;
    }
  }

  return null;
}

function findAssistantMessageForStream(state: AgentState, messageId?: string) {
  if (messageId) {
    return state.messages.find(
      (message) => message.role === 'assistant' && (message.streamMessageId === messageId || message.id === messageId)
    );
  }

  const lastMessage = state.messages[state.messages.length - 1];
  return lastMessage?.role === 'assistant' ? lastMessage : undefined;
}

function resolveAgentRunStreamId(run: AgentRun) {
  const returnedStreamId = run.streamId ?? (run as { streamID?: string }).streamID;
  if (returnedStreamId) {
    return returnedStreamId;
  }

  if (run.conversationId) {
    return run.conversationId;
  }

  return null;
}

export const createAgentRun = createAsyncThunk<AgentRun, CreateAgentRunArgs, { state: RootState }>(
  'agent/createRun',
  async (args, { getState }) => {
    const state = getState();
    const conversationId = args.conversationId ?? state.agent.currentConversationId ?? undefined;
    // With none loaded, the server uses the owner's default.
    const model = chosenModel(state.agent.models ?? [], state.agent.selectedModelKey);

    const payload: AgentRunCreateRequest = {
      ...args,
      modelProvider: args.modelProvider ?? model?.provider,
      modelName: args.modelName ?? model?.name,
      stream: true
    };
    if (conversationId) {
      payload.conversationId = conversationId;
    }

    return apiClient.post<AgentRun>('agent/runs', payload);
  }
);

export const fetchAgentModels = createAsyncThunk<AgentModel[]>('agent/fetchModels', () =>
  apiClient.get<AgentModel[]>('agent/models')
);

export const listAgentConversations = createAsyncThunk<AgentConversation[]>('agent/listConversations', async () => {
  return apiClient.get<AgentConversation[]>('agent/conversations');
});

export const fetchAgentConversationMessages = createAsyncThunk<{ conversationId: string; messages: ConversationMessage[] }, string>(
  'agent/fetchConversationMessages',
  async (conversationId) => {
    const response = await apiClient.get<ConversationMessagesResponse>(`agent/conversations/${conversationId}/messages`);
    return {
      conversationId,
      messages: normalizeConversationMessagesResponse(response)
    };
  }
);

export const deleteAgentConversation = createAsyncThunk<string, string>('agent/deleteConversation', async (conversationId) => {
  await apiClient.delete<{ message: string }>(`agent/conversations/${conversationId}`);
  return conversationId;
});

const agentSlice = createSlice({
  name: 'agent',
  initialState,
  reducers: {
    appendAgentTextDelta: (state, action: PayloadAction<AppendAgentTextDeltaPayload>) => {
      const text = action.payload.text;
      if (!text) {
        return;
      }

      const targetMessage = findAssistantMessageForStream(state, action.payload.messageId);
      if (targetMessage) {
        // Beside thinking or a tool, the text keeps its place among them.
        if (targetMessage.parts?.length) targetMessage.parts = appendStreamed(orderedParts(targetMessage), 'TEXT', text);
        targetMessage.text += text;
        targetMessage.eventName = targetMessage.eventName ?? TEXT_DELTA_EVENT;
        targetMessage.streamMessageId = action.payload.messageId ?? targetMessage.streamMessageId;
        syncCurrentChatHistory(state);
        return;
      }

      appendAssistantMessage(state, {
        eventName: TEXT_DELTA_EVENT,
        text,
        runId: state.currentRunId ?? undefined,
        streamMessageId: action.payload.messageId
      });
      syncCurrentChatHistory(state);
    },
    appendAgentReasoningDelta: (state, action: PayloadAction<AppendAgentTextDeltaPayload>) => {
      const { text, messageId } = action.payload;
      if (!text) {
        return;
      }

      const targetMessage = findAssistantMessageForStream(state, messageId);
      if (targetMessage) {
        targetMessage.parts = appendStreamed(orderedParts(targetMessage), 'REASONING', text);
      } else {
        appendAssistantMessage(state, {
          eventName: TEXT_DELTA_EVENT,
          text: '',
          parts: [{ type: 'REASONING', content: text }],
          runId: state.currentRunId ?? undefined,
          streamMessageId: messageId
        });
      }
      syncCurrentChatHistory(state);
    },
    updateAgentConversationTitle: (state, action: PayloadAction<{ conversationId: string; title: string }>) => {
      const conversation = state.chatHistoryById[action.payload.conversationId];
      if (conversation) {
        conversation.title = action.payload.title;
      }
    },
    appendAgentEvent: (state, action: PayloadAction<AppendAgentEventPayload>) => {
      appendAssistantMessage(state, {
        eventName: action.payload.eventName,
        text: action.payload.text,
        runId: state.currentRunId ?? undefined
      });
      syncCurrentChatHistory(state);
    },
    appendAgentMessagePart: (state, action: PayloadAction<AppendAgentMessagePartPayload>) => {
      const targetMessage = findAssistantMessageForStream(state, action.payload.messageId);
      if (targetMessage) {
        targetMessage.parts = mergeMessageParts(orderedParts(targetMessage), [action.payload.part]);
        targetMessage.eventName = action.payload.eventName ?? targetMessage.eventName ?? TEXT_DELTA_EVENT;
        targetMessage.streamMessageId = action.payload.messageId ?? targetMessage.streamMessageId;
        syncCurrentChatHistory(state);
        return;
      }

      appendAssistantMessage(state, {
        eventName: action.payload.eventName ?? TEXT_DELTA_EVENT,
        text: '',
        parts: [action.payload.part],
        runId: state.currentRunId ?? undefined,
        streamMessageId: action.payload.messageId
      });
      syncCurrentChatHistory(state);
    },
    clearAgentChat: (state) => {
      syncCurrentChatHistory(state);
      state.messages = [];
      state.currentRunId = null;
      state.currentConversationId = null;
      state.currentStreamId = null;
      state.createRunLoading = 'idle';
      state.error = null;
    },
    setSelectedAgentModel: (state, action: PayloadAction<string>) => {
      state.selectedModelKey = action.payload;
    },
    selectAgentConversation: (state, action: PayloadAction<string>) => {
      const conversation = state.chatHistoryById[action.payload];
      if (!conversation) {
        return;
      }

      syncCurrentChatHistory(state);
      state.messages = cloneChatMessages(conversation.messages);
      state.currentConversationId = conversation.id;
      state.currentStreamId = conversation.streamId ?? null;
      state.currentRunId = lastRunId(conversation.messages);
      state.createRunLoading = 'idle';
      state.error = null;
      moveConversationToFront(state, conversation.id);
    }
  },
  extraReducers: (builder) => {
    builder
      .addCase(createAgentRun.pending, (state, action) => {
        state.createRunLoading = 'pending';
        state.error = null;
        state.messages.push({
          id: nextMessageID(state, 'user-message'),
          role: 'user',
          text: action.meta.arg.message
        });
        syncCurrentChatHistory(state);
      })
      .addCase(createAgentRun.fulfilled, (state, action) => {
        state.createRunLoading = 'success';
        state.error = null;
        state.runsById[action.payload.id] = action.payload;
        state.currentRunId = action.payload.id;
        state.currentConversationId = action.payload.conversationId ?? state.currentConversationId;
        state.currentStreamId = resolveAgentRunStreamId(action.payload) ?? state.currentStreamId;

        if (action.payload.finalMessage) {
          appendAssistantMessage(state, {
            eventName: 'agent::chat::message',
            text: action.payload.finalMessage,
            runId: action.payload.id
          });
        }

        if (action.payload.conversationId) {
          upsertChatHistory(state, action.payload.conversationId, {
            title: action.payload.conversation?.title ?? undefined,
            metadata: action.payload.conversation?.metadata ?? action.payload.metadata,
            streamId: resolveAgentRunStreamId(action.payload) ?? undefined,
            updatedAt: action.payload.updatedAt ?? action.payload.createdAt
          });
        }
      })
      .addCase(createAgentRun.rejected, (state, action) => {
        const errorMessage = action.error.message ?? 'Failed to start agent run';
        state.createRunLoading = 'error';
        state.error = errorMessage;
        appendAssistantMessage(state, {
          eventName: AGENT_ERROR_EVENT,
          text: errorMessage
        });
        syncCurrentChatHistory(state);
      })
      .addCase(fetchAgentModels.fulfilled, (state, action) => {
        state.models = action.payload ?? [];
      })
      .addCase(listAgentConversations.fulfilled, (state, action) => {
        mergeConversationHistory(state, action.payload);
      })
      .addCase(fetchAgentConversationMessages.fulfilled, (state, action) => {
        const existing = state.chatHistoryById[action.payload.conversationId];
        const messages = chatMessagesFromConversationMessages(action.payload.messages);
        state.chatHistoryById[action.payload.conversationId] = {
          id: action.payload.conversationId,
          title: existing?.title ?? chatTitleFromMessages(messages),
          messages,
          metadata: existing?.metadata,
          streamId: existing?.streamId ?? action.payload.conversationId,
          updatedAt: existing?.updatedAt
        };

        if (state.currentConversationId === action.payload.conversationId) {
          state.messages = cloneChatMessages(messages);
          state.currentRunId = lastRunId(messages);
          state.currentStreamId = state.chatHistoryById[action.payload.conversationId].streamId ?? null;
        }
      })
      .addCase(deleteAgentConversation.fulfilled, (state, action) => {
        delete state.chatHistoryById[action.payload];
        state.chatHistoryOrder = state.chatHistoryOrder.filter((id) => id !== action.payload);
        if (state.currentConversationId === action.payload) {
          state.messages = [];
          state.currentRunId = null;
          state.currentConversationId = null;
          state.currentStreamId = null;
          state.createRunLoading = 'idle';
        }
      });
  }
});

export const {
  appendAgentEvent,
  appendAgentMessagePart,
  appendAgentReasoningDelta,
  appendAgentTextDelta,
  clearAgentChat,
  selectAgentConversation,
  setSelectedAgentModel,
  updateAgentConversationTitle
} = agentSlice.actions;

export const selectAgentMessages = (state: RootState) => state.agent.messages;
// Kept between calls: a new array each time would re-render the chat on every store update.
export const selectAgentChatHistory = createSelector(
  [(state: RootState) => state.agent.chatHistoryOrder, (state: RootState) => state.agent.chatHistoryById],
  (order, byId) =>
    Array.from(new Set(order))
      .map((id) => byId[id])
      .filter((conversation): conversation is AgentChatHistoryItem => Boolean(conversation))
);
export const selectAgentCreateRunLoading = (state: RootState) => state.agent.createRunLoading;
export const selectCurrentAgentConversationId = (state: RootState) => state.agent.currentConversationId;
export const selectCurrentAgentStreamId = (state: RootState) => state.agent.currentStreamId;
export const selectAgentModels = (state: RootState) => state.agent.models;
export const selectSelectedAgentModelKey = (state: RootState) => state.agent.selectedModelKey;

export default agentSlice.reducer;

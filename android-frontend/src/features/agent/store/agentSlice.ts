import { createAsyncThunk, createSelector, createSlice, type PayloadAction } from '@reduxjs/toolkit';
import type { RootState } from '../../../app/store';
import { apiClient } from '../../../utils/api';
import { AGENT_ERROR_EVENT, AGENT_MESSAGE_EVENT, STOPPED_TEXT, TEXT_DELTA_EVENT } from '../agentEvents';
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
import {
  appendStreamed,
  chatMessagesFromConversationMessages,
  mergeMessageParts,
  orderedParts,
  withUnsaved
} from './conversationMessages';

const initialState: AgentState = {
  messages: [],
  chatHistoryById: {},
  chatHistoryOrder: [],
  runs: {},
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

/** The chat and the message in it that a streamed event is for. */
export type StreamTarget = { conversationId: string; messageId?: string; runId?: string };

type AppendAgentTextDeltaPayload = StreamTarget & { text: string };

type ConversationMessagesResponse = ConversationMessage[] | { messages?: ConversationMessage[] };

function nextMessageID(state: AgentState, prefix: string) {
  state.nextMessageId += 1;
  return `${prefix}-${state.nextMessageId}`;
}

function appendAssistantMessage(
  state: AgentState,
  messages: AgentChatMessage[],
  message: Omit<AgentChatMessage, 'id' | 'role'>
) {
  messages.push({
    id: nextMessageID(state, 'agent-message'),
    role: 'assistant',
    ...message
  });
}

function normalizeConversationMessagesResponse(response: ConversationMessagesResponse) {
  return Array.isArray(response) ? response : response.messages ?? [];
}

/**
 * The messages an event adds to: the open chat's, or those of one kept in the
 * history. None when its run has ended here, or isn't the one being followed.
 */
function streamedMessages(state: AgentState, { conversationId, runId }: StreamTarget) {
  const run = state.runs[conversationId];
  if (runId && run && (!run.isActive || (run.id && run.id !== runId))) return undefined;
  return messagesOf(state, conversationId);
}

function messagesOf(state: AgentState, conversationId: string) {
  return conversationId === state.currentConversationId
    ? state.messages
    : state.chatHistoryById[conversationId]?.messages;
}

/** The message an event is for, started here when it's the first one. */
function streamTarget(state: AgentState, messages: AgentChatMessage[], { messageId, runId }: StreamTarget) {
  const last = messages[messages.length - 1];
  const existing = messageId
    ? messages.find(
        (message) => message.role === 'assistant' && (message.streamMessageId === messageId || message.id === messageId)
      )
    : last?.role === 'assistant'
      ? last
      : undefined;
  if (existing) {
    existing.eventName = existing.eventName ?? TEXT_DELTA_EVENT;
    existing.streamMessageId = messageId ?? existing.streamMessageId;
    return existing;
  }
  appendAssistantMessage(state, messages, { eventName: TEXT_DELTA_EVENT, text: '', runId, streamMessageId: messageId });
  return messages[messages.length - 1];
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

/** Stops the answer a chat is waiting for. */
export const cancelAgentRun = createAsyncThunk<Pick<AgentRun, 'status'>, { conversationId: string; runId: string }>(
  'agent/cancelRun',
  ({ runId }) => apiClient.post<AgentRun>(`agent/runs/${runId}/cancel`, {})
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
      const { text } = action.payload;
      const messages = streamedMessages(state, action.payload);
      if (!text || !messages) {
        return;
      }

      const target = streamTarget(state, messages, action.payload);
      // Beside thinking or a tool, the text keeps its place among them.
      if (target.parts?.length) target.parts = appendStreamed(orderedParts(target), 'TEXT', text);
      target.text += text;
      syncCurrentChatHistory(state);
    },
    appendAgentReasoningDelta: (state, action: PayloadAction<AppendAgentTextDeltaPayload>) => {
      const { text } = action.payload;
      const messages = streamedMessages(state, action.payload);
      if (!text || !messages) {
        return;
      }

      const target = streamTarget(state, messages, action.payload);
      target.parts = appendStreamed(orderedParts(target), 'REASONING', text);
      syncCurrentChatHistory(state);
    },
    appendAgentMessagePart: (state, action: PayloadAction<StreamTarget & { part: MessagePart }>) => {
      const messages = streamedMessages(state, action.payload);
      if (!messages) {
        return;
      }

      const target = streamTarget(state, messages, action.payload);
      target.parts = mergeMessageParts(orderedParts(target), [action.payload.part]);
      syncCurrentChatHistory(state);
    },
    /** The run is over, with something to say about it unless it was answered. */
    endAgentRun: (state, action: PayloadAction<StreamTarget & { eventName?: string; text?: string }>) => {
      const { conversationId, runId, eventName, text } = action.payload;
      const messages = streamedMessages(state, action.payload);
      if (messages && eventName && text) {
        appendAssistantMessage(state, messages, { eventName, text, runId });
        syncCurrentChatHistory(state);
      }
      const run = state.runs[conversationId];
      if (run && (!runId || !run.id || run.id === runId)) run.isActive = false;
    },
    updateAgentConversationTitle: (state, action: PayloadAction<{ conversationId: string; title: string }>) => {
      const conversation = state.chatHistoryById[action.payload.conversationId];
      if (conversation) {
        conversation.title = action.payload.title;
      }
    },
    clearAgentChat: (state) => {
      syncCurrentChatHistory(state);
      state.messages = [];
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
        const { conversationId } = action.meta.arg;
        if (conversationId) state.runs[conversationId] = { id: null, isActive: true };
        syncCurrentChatHistory(state);
      })
      .addCase(createAgentRun.fulfilled, (state, action) => {
        state.createRunLoading = 'success';
        state.error = null;
        state.currentConversationId = action.payload.conversationId ?? state.currentConversationId;
        const chatId = state.currentConversationId;
        // A quick answer can end before the request that asked for it returns.
        if (chatId && state.runs[chatId]?.isActive !== false) {
          const ended = ['COMPLETED', 'FAILED', 'CANCELLED'].includes(action.payload.status);
          state.runs[chatId] = { id: action.payload.id, isActive: !ended };
        }
        state.currentStreamId = resolveAgentRunStreamId(action.payload) ?? state.currentStreamId;

        if (action.payload.finalMessage) {
          appendAssistantMessage(state, state.messages, {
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
        appendAssistantMessage(state, state.messages, {
          eventName: AGENT_ERROR_EVENT,
          text: errorMessage
        });
        const { conversationId } = action.meta.arg;
        if (conversationId) state.runs[conversationId] = { id: null, isActive: false };
        syncCurrentChatHistory(state);
      })
      .addCase(cancelAgentRun.fulfilled, (state, action) => {
        // It may have finished just before.
        const text = action.payload.status === 'CANCELLED' ? STOPPED_TEXT : undefined;
        agentSlice.caseReducers.endAgentRun(state, {
          type: 'agent/endAgentRun',
          payload: { ...action.meta.arg, eventName: AGENT_MESSAGE_EVENT, text }
        });
      })
      .addCase(fetchAgentModels.fulfilled, (state, action) => {
        state.models = action.payload ?? [];
      })
      .addCase(listAgentConversations.fulfilled, (state, action) => {
        mergeConversationHistory(state, action.payload);
      })
      .addCase(fetchAgentConversationMessages.fulfilled, (state, action) => {
        const existing = state.chatHistoryById[action.payload.conversationId];
        const saved = chatMessagesFromConversationMessages(action.payload.messages);
        const run = state.runs[action.payload.conversationId];
        const messages = withUnsaved(saved, messagesOf(state, action.payload.conversationId) ?? [], run);
        // The whole answer is here, so what is still on its way would repeat it.
        if (run?.isActive && messages === saved) run.isActive = false;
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
          state.currentStreamId = state.chatHistoryById[action.payload.conversationId].streamId ?? null;
        }
      })
      .addCase(deleteAgentConversation.fulfilled, (state, action) => {
        delete state.chatHistoryById[action.payload];
        delete state.runs[action.payload];
        state.chatHistoryOrder = state.chatHistoryOrder.filter((id) => id !== action.payload);
        if (state.currentConversationId === action.payload) {
          state.messages = [];
          state.currentConversationId = null;
          state.currentStreamId = null;
          state.createRunLoading = 'idle';
        }
      });
  }
});

export const {
  appendAgentMessagePart,
  appendAgentReasoningDelta,
  appendAgentTextDelta,
  clearAgentChat,
  endAgentRun,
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
export const selectAgentRuns = (state: RootState) => state.agent.runs;
/** The chats to hear from: the open one, and any still being answered. */
export const selectFollowedChats = createSelector(
  [(state: RootState) => state.agent.currentStreamId, selectAgentRuns],
  (open, runs) => [...new Set([open, ...Object.keys(runs).filter((id) => runs[id].isActive)])].filter((id) => id !== null)
);
export const selectAgentModels = (state: RootState) => state.agent.models;
export const selectSelectedAgentModelKey = (state: RootState) => state.agent.selectedModelKey;

export default agentSlice.reducer;

import { createAsyncThunk, createSelector, createSlice, type PayloadAction } from '@reduxjs/toolkit';
import type { RootState } from '@/app/store';
import { apiClient, LoadingState } from '@/utils';
import { chosenModel, type AgentModel } from '../chatModels';
import { AgentMessageKind } from '../protocol';
import type {
  AgentChatHistoryItem,
  AgentConversation,
  AgentRun,
  AgentRunCreateRequest,
  AgentState,
  ConversationMessage,
  ConversationUsage,
  MessagePart,
} from '../types/agent.types';
import {
  chatTitleFromMessages,
  cloneChatMessages,
  mergeConversationHistory,
  moveConversationToFront,
  syncCurrentChatHistory,
  upsertChatHistory,
} from './chatHistory';
import {
  appendAssistantMessage,
  appendStreamText,
  lastRunId,
  nextMessageID,
  streamTarget,
  updateToolPart,
} from './chatMessages';
import { chatMessagesFromConversationMessages } from './conversationMessages';

const NO_CONVERSATION = {
  messages: [],
  currentRunId: null,
  currentConversationId: null,
  currentStreamId: null,
  createRunLoading: LoadingState.IDLE,
};

const initialState: AgentState = {
  ...NO_CONVERSATION,
  chatHistoryById: {},
  chatHistoryOrder: [],
  runsById: {},
  models: null,
  selectedModelKey: '',
  error: null,
  nextMessageId: 0,
  usageByConversation: {},
  usageByRun: {},
};

type CreateAgentRunArgs = Pick<
  AgentRunCreateRequest,
  'message' | 'conversationId' | 'title' | 'modelProvider' | 'modelName' | 'temperature' | 'maxTokens' | 'metadata'
>;

type StreamDelta = { text: string; messageId?: string };

type ConversationMessagesResponse = ConversationMessage[] | { messages?: ConversationMessage[] };

function resolveAgentRunStreamId(run: AgentRun) {
  const returnedStreamId = run.streamId ?? (run as { streamID?: string }).streamID;
  return returnedStreamId || run.conversationId || null;
}

export const createAgentRun = createAsyncThunk<AgentRun, CreateAgentRunArgs>(
  'agent/createRun',
  async (args, { getState }) => {
    const state = getState() as RootState;
    const conversationId = args.conversationId ?? state.agent.currentConversationId ?? undefined;
    // With none loaded, the server uses the owner's default.
    const model = chosenModel(state.agent.models ?? [], state.agent.selectedModelKey);

    const payload: AgentRunCreateRequest = {
      ...args,
      modelProvider: args.modelProvider ?? model?.provider,
      modelName: args.modelName ?? model?.name,
      stream: true,
    };
    if (conversationId) payload.conversationId = conversationId;
    return apiClient.post<AgentRun>('agent/runs', payload);
  },
);

export const fetchAgentModels = createAsyncThunk<AgentModel[]>('agent/fetchModels', () =>
  apiClient.get<AgentModel[]>('agent/models'),
);

export const listAgentConversations = createAsyncThunk<AgentConversation[]>('agent/listConversations', () =>
  apiClient.get<AgentConversation[]>('agent/conversations'),
);

export const fetchAgentConversationUsage = createAsyncThunk<
  { conversationId: string; usage: ConversationUsage },
  string
>('agent/fetchConversationUsage', async (conversationId) => ({
  conversationId,
  usage: await apiClient.get<ConversationUsage>(`agent/conversations/${conversationId}/usage`),
}));

export const fetchAgentConversationMessages = createAsyncThunk<
  { conversationId: string; messages: ConversationMessage[] },
  string
>('agent/fetchConversationMessages', async (conversationId) => {
  const response = await apiClient.get<ConversationMessagesResponse>(`agent/conversations/${conversationId}/messages`);
  return { conversationId, messages: Array.isArray(response) ? response : (response.messages ?? []) };
});

export const deleteAgentConversation = createAsyncThunk<string, string>(
  'agent/deleteConversation',
  async (conversationId) => {
    await apiClient.delete<{ message: string }>(`agent/conversations/${conversationId}`);
    return conversationId;
  },
);

const agentSlice = createSlice({
  name: 'agent',
  initialState,
  reducers: {
    appendAgentReasoningDelta: (state, action: PayloadAction<StreamDelta>) => {
      const { text, messageId } = action.payload;
      if (!text) return;
      const target = streamTarget(state, messageId);
      const parts = target.parts ?? (target.parts = []);
      const last = parts[parts.length - 1];
      if (last?.type === 'REASONING') {
        last.content = (last.content ?? '') + text;
      } else {
        parts.push({ type: 'REASONING', content: text });
      }
      syncCurrentChatHistory(state);
    },
    appendAgentTextDelta: (state, action: PayloadAction<StreamDelta>) => {
      const { text, messageId } = action.payload;
      if (!text) return;
      const target = streamTarget(state, messageId);
      appendStreamText(target, text);
      target.eventName = target.eventName ?? AgentMessageKind.text;
      target.streamMessageId = messageId ?? target.streamMessageId;
      syncCurrentChatHistory(state);
    },
    appendAgentEvent: (state, action: PayloadAction<{ eventName: string; text: string }>) => {
      appendAssistantMessage(state, { ...action.payload, runId: state.currentRunId ?? undefined });
      syncCurrentChatHistory(state);
    },
    appendAgentMessagePart: (
      state,
      action: PayloadAction<{ part: MessagePart; eventName?: string; messageId?: string }>,
    ) => {
      const { part, eventName, messageId } = action.payload;
      if (part.type.toUpperCase() !== 'TOOL_CALL' || !updateToolPart(state, part, messageId)) {
        const target = streamTarget(state, messageId);
        if (!target.parts && target.text) target.parts = [{ type: 'TEXT', content: target.text }];
        target.parts = [...(target.parts ?? []), part];
        target.eventName = eventName ?? target.eventName ?? AgentMessageKind.text;
        target.streamMessageId = messageId ?? target.streamMessageId;
      }
      syncCurrentChatHistory(state);
    },
    clearAgentChat: (state) => {
      syncCurrentChatHistory(state);
      Object.assign(state, NO_CONVERSATION, { error: null });
    },
    setSelectedAgentModel: (state, action: PayloadAction<string>) => {
      state.selectedModelKey = action.payload;
    },
    updateAgentConversationTitle: (state, action: PayloadAction<{ conversationId: string; title: string }>) => {
      const conversation = state.chatHistoryById[action.payload.conversationId];
      if (conversation) conversation.title = action.payload.title;
    },
    selectAgentConversation: (state, action: PayloadAction<string>) => {
      const conversation = state.chatHistoryById[action.payload];
      if (!conversation) return;
      syncCurrentChatHistory(state);
      state.messages = cloneChatMessages(conversation.messages);
      state.currentConversationId = conversation.id;
      state.currentStreamId = conversation.streamId ?? null;
      state.currentRunId = lastRunId(conversation.messages);
      state.createRunLoading = LoadingState.IDLE;
      state.error = null;
      moveConversationToFront(state, conversation.id);
    },
  },
  extraReducers: (builder) => {
    builder
      .addCase(createAgentRun.pending, (state, action) => {
        state.createRunLoading = LoadingState.PENDING;
        state.error = null;
        state.messages.push({
          id: nextMessageID(state, 'user-message'),
          role: 'user',
          text: action.meta.arg.message,
        });
        syncCurrentChatHistory(state);
      })
      .addCase(createAgentRun.fulfilled, (state, action) => {
        state.createRunLoading = LoadingState.SUCCESS;
        state.error = null;
        if (action.payload.id) {
          state.runsById[action.payload.id] = action.payload;
          state.currentRunId = action.payload.id;
        }
        state.currentConversationId = action.payload.conversationId ?? state.currentConversationId;
        state.currentStreamId = resolveAgentRunStreamId(action.payload) ?? state.currentStreamId;

        if (action.payload.finalMessage) {
          appendAssistantMessage(state, {
            eventName: AgentMessageKind.message,
            text: action.payload.finalMessage,
            runId: action.payload.id,
          });
        }

        if (action.payload.conversationId) {
          upsertChatHistory(state, action.payload.conversationId, {
            title: action.payload.conversation?.title ?? undefined,
            metadata: action.payload.conversation?.metadata ?? action.payload.metadata,
            streamId: resolveAgentRunStreamId(action.payload) ?? undefined,
            updatedAt: action.payload.updatedAt ?? action.payload.createdAt,
          });
        }
      })
      .addCase(createAgentRun.rejected, (state, action) => {
        const errorMessage = action.error.message ?? 'Failed to start agent run';
        state.createRunLoading = LoadingState.ERROR;
        state.error = errorMessage;
        appendAssistantMessage(state, { eventName: AgentMessageKind.error, text: errorMessage });
        syncCurrentChatHistory(state);
      })
      .addCase(fetchAgentModels.fulfilled, (state, action) => {
        state.models = action.payload ?? [];
      })
      .addCase(listAgentConversations.fulfilled, (state, action) => {
        mergeConversationHistory(state, action.payload);
        for (const conversation of action.payload ?? []) {
          if (conversation.usage) state.usageByConversation[conversation.id] = conversation.usage;
        }
      })
      .addCase(fetchAgentConversationUsage.fulfilled, (state, action) => {
        const { conversationId, usage } = action.payload;
        if (usage.total.calls > 0) state.usageByConversation[conversationId] = usage.total;
        Object.assign(state.usageByRun, usage.runs);
      })
      .addCase(fetchAgentConversationMessages.fulfilled, (state, action) => {
        const { conversationId } = action.payload;
        const existing = state.chatHistoryById[conversationId];
        const messages = chatMessagesFromConversationMessages(action.payload.messages);
        const streamId = existing?.streamId ?? conversationId;
        state.chatHistoryById[conversationId] = {
          id: conversationId,
          title: existing?.title ?? chatTitleFromMessages(messages),
          messages,
          metadata: existing?.metadata,
          streamId,
          updatedAt: existing?.updatedAt,
        };

        if (state.currentConversationId === conversationId) {
          state.messages = cloneChatMessages(messages);
          state.currentRunId = lastRunId(messages);
          state.currentStreamId = streamId;
        }
      })
      .addCase(deleteAgentConversation.fulfilled, (state, action) => {
        delete state.chatHistoryById[action.payload];
        state.chatHistoryOrder = state.chatHistoryOrder.filter((id) => id !== action.payload);
        if (state.currentConversationId === action.payload) {
          Object.assign(state, NO_CONVERSATION);
        }
      });
  },
});

export const {
  appendAgentEvent,
  appendAgentMessagePart,
  appendAgentReasoningDelta,
  appendAgentTextDelta,
  clearAgentChat,
  selectAgentConversation,
  setSelectedAgentModel,
  updateAgentConversationTitle,
} = agentSlice.actions;

export const selectAgentMessages = (state: RootState) => state.agent.messages;
// Kept between calls: a new array each time would re-render the chat on every store update.
export const selectAgentChatHistory = createSelector(
  [(state: RootState) => state.agent.chatHistoryOrder, (state: RootState) => state.agent.chatHistoryById],
  (order, byId) =>
    Array.from(new Set(order))
      .map((id) => byId[id])
      .filter((conversation): conversation is AgentChatHistoryItem => Boolean(conversation)),
);
export const selectAgentCreateRunLoading = (state: RootState) => state.agent.createRunLoading;
export const selectCurrentAgentConversationId = (state: RootState) => state.agent.currentConversationId;
export const selectCurrentAgentStreamId = (state: RootState) => state.agent.currentStreamId;
export const selectAgentModels = (state: RootState) => state.agent.models;
export const selectSelectedAgentModelKey = (state: RootState) => state.agent.selectedModelKey;

export default agentSlice.reducer;

export const selectConversationUsage = (state: RootState, conversationId: string | null) =>
  conversationId ? state.agent.usageByConversation[conversationId] : undefined;
export const selectRunUsage = (state: RootState) => state.agent.usageByRun;

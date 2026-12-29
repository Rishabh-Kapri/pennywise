import type { AgentModel } from '../chatModels';
import type { ModelUsage } from '@/features/jobs/types/job.types';
import type { LoadingState } from '@/utils';

export type AgentRunStatus =
  | 'QUEUED'
  | 'RUNNING'
  | 'COMPLETED'
  | 'FAILED'
  | 'CANCELLED';

export type ConversationRole = 'USER' | 'ASSISTANT' | 'TOOL' | 'SYSTEM';

export type AgentEventMessageData = {
  runId?: string;
  id?: string;
  type: string;
  message: unknown;
};

export type MessagePart = {
  type: string;
  content?: string;
  id?: string;
  name?: string;
  displayName?: string;
  summary?: string;
  args?: Record<string, unknown>;
  result?: unknown;
  status?: 'pending' | 'completed';
};

export type MessageContent = {
  id?: string;
  role?: ConversationRole | Lowercase<ConversationRole>;
  parts?: MessagePart[];
  createdAt?: string;
  created_at?: string;
};

export type ConversationMessageContent = MessagePart[] | MessageContent | MessageContent[];

export type AgentConversation = {
  id: string;
  agentKey: string;
  userId: string;
  budgetId: string;
  title?: string;
  metadata?: Record<string, unknown>;
  /** What the conversation's model calls cost so far (the list carries it). */
  usage?: ModelUsage;
  createdAt: string;
  updatedAt: string;
};

/** GET /agent/conversations/:id/usage: in all, and per run (one answer). */
export type ConversationUsage = {
  total: ModelUsage;
  runs: Record<string, ModelUsage>;
};

export type ConversationMessage = {
  id: string;
  conversationId: string;
  runId?: string;
  sequence: number;
  content?: ConversationMessageContent | string;
  role?: ConversationRole;
  text?: string;
  metadata?: Record<string, unknown>;
  createdAt: string;
  updatedAt: string;
};

export type AgentRunCreateRequest = {
  message: string;
  budgetId?: string;
  runId?: string;
  agentKey?: string;
  conversationId?: string;
  title?: string;
  modelProvider?: string;
  modelName?: string;
  temperature?: number;
  maxTokens?: number;
  stream?: boolean;
  conversationMetadata?: Record<string, unknown>;
  messageMetadata?: Record<string, unknown>;
  metadata?: Record<string, unknown>;
};

export type AgentRun = {
  id: string;
  agentKey: string;
  userId?: string;
  budgetId?: string;
  conversationId?: string;
  streamId?: string;
  status: AgentRunStatus;
  modelProvider?: string;
  modelName?: string;
  temperature?: number;
  maxTokens?: number;
  userMessage?: string;
  finalMessage?: string;
  error?: string;
  traceId?: string;
  startedAt?: string;
  completedAt?: string;
  createdAt?: string;
  updatedAt?: string;
  metadata?: Record<string, unknown>;
  conversation?: AgentConversation;
  messages?: ConversationMessage[];
};

export type AgentChatMessage = {
  id: string;
  role: 'user' | 'assistant';
  text: string;
  parts?: MessagePart[];
  eventName?: string;
  runId?: string;
  streamMessageId?: string;
};

export type AgentChatHistoryItem = {
  id: string;
  title: string;
  messages: AgentChatMessage[];
  metadata?: Record<string, unknown>;
  streamId?: string;
  updatedAt?: string;
};

/** The last answer asked for in a chat. */
export type ChatRun = {
  /** Null until the server has accepted the question. */
  id: string | null;
  isActive: boolean;
  /** What it is doing, or how it ended. */
  phase: string;
};

export type AgentState = {
  messages: AgentChatMessage[];
  chatHistoryById: Record<string, AgentChatHistoryItem>;
  chatHistoryOrder: string[];
  /** By conversation, so one chat can be answered while another is open. */
  runs: Record<string, ChatRun>;
  currentConversationId: string | null;
  currentStreamId: string | null;
  /** What the assistant can answer with; null until they load. */
  models: AgentModel[] | null;
  /** The picked model's key; blank for the default. */
  selectedModelKey: string;
  createRunLoading: LoadingState;
  error: string | null;
  nextMessageId: number;
  /** Each conversation's total, from the list and from its usage. */
  usageByConversation: Record<string, ModelUsage>;
  /** Each run's usage, for the answer it wrote. */
  usageByRun: Record<string, ModelUsage>;
};

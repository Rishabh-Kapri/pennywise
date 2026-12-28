import { apiClient } from '../../utils/api';
import type { ListedModel, ModelLimits } from './listedModels';
import type { ModelPrivacy } from './modelPrivacy';

export type AIProviderName = 'openai' | 'anthropic' | 'openrouter' | 'ollama' | 'lumo' | 'typesafe';
export type AIModelKind = 'chat' | 'decision' | 'embedding';

/** A saved key. The key itself never comes back. */
export interface AIProvider {
  id: string;
  provider: AIProviderName;
  hasApiKey: boolean;
  apiKeyHint?: string;
  baseUrl?: string;
  enabled: boolean;
  /** What every model on the key may be sent, by task, unless the model has its own rule. */
  privacy?: ModelPrivacy;
}

export interface AIModel extends ModelLimits {
  id: string;
  providerId: string;
  provider: AIProviderName;
  kind: AIModelKind;
  slug: string;
  endpoint?: string;
  /** What it may be sent, by task: its own rules over its key's. */
  privacy?: ModelPrivacy;
  isDefault: boolean;
  enabled: boolean;
  priority: number;
  lastVerifiedAt?: string;
  lastError?: string;
  /**
   * What the user says the model costs, in millionths of a US dollar, for
   * providers that report no cost (TypeSafe, Lumo). A provider's own cost wins.
   */
  pricePerCallMicros?: number;
  priceInputPerMTokMicros?: number;
  priceOutputPerMTokMicros?: number;
}

/** PUT /ai-models/:id/pricing. Replaces every price (omitted = cleared) and reprices past calls. */
export type AIModelPricing = Pick<AIModel, 'pricePerCallMicros' | 'priceInputPerMTokMicros' | 'priceOutputPerMTokMicros'>;

export interface AIModelTestResult {
  ok: boolean;
  model?: string;
  error?: string;
  latencyMs: number;
}

export const AI_PROVIDERS: Record<
  AIProviderName,
  {
    label: string;
    mark: string;
    defaultChatModel: string;
    defaultEmbeddingModel?: string;
    selfHosted?: boolean;
    serverPlaceholder?: string;
    /** Its models can be picked from the provider's own list. */
    listsModels?: boolean;
    /** Set only for decision-only providers, which fill in the model form. */
    decisionModel?: { slug: string; endpoint: string };
  }
> = {
  openai: { label: 'OpenAI', mark: 'OA', defaultChatModel: 'gpt-4o-mini', listsModels: true },
  anthropic: { label: 'Anthropic', mark: 'An', defaultChatModel: 'claude-haiku-4-5', listsModels: true },
  openrouter: {
    label: 'OpenRouter',
    mark: 'OR',
    defaultChatModel: 'google/gemini-2.5-flash',
    defaultEmbeddingModel: 'baai/bge-m3',
    listsModels: true
  },
  ollama: {
    label: 'Ollama (self-hosted)',
    mark: 'Ol',
    defaultChatModel: 'gemma4:12b',
    defaultEmbeddingModel: 'bge-m3',
    selfHosted: true,
    serverPlaceholder: 'http://192.168.1.20:11434',
    listsModels: true
  },
  lumo: {
    label: 'Lumo (lumo-tamer)',
    mark: 'Lu',
    defaultChatModel: 'lumo-max',
    selfHosted: true,
    serverPlaceholder: 'http://192.168.1.20:3003'
  },
  typesafe: {
    label: 'TypeSafe (Jev)',
    mark: 'TS',
    defaultChatModel: '',
    decisionModel: { slug: 'jev-latest', endpoint: 'https://api.typesafe.ai/v1/systemone' }
  }
};

export const PROVIDER_NAMES = Object.keys(AI_PROVIDERS) as AIProviderName[];

export const MODEL_KINDS: { kind: AIModelKind; title: string; description: string; noun: string; empty: string }[] = [
  {
    kind: 'chat',
    title: 'Chat models',
    description: 'Read bank emails, predict payees and categories, and run the assistant.',
    noun: 'chat model',
    empty: 'No chat models yet.'
  },
  {
    kind: 'decision',
    title: 'Decision models',
    description: 'Small, cheap classification models called through a decisions API.',
    noun: 'decision model',
    empty: 'No decision models yet.'
  },
  {
    kind: 'embedding',
    title: 'Embedding models',
    description: 'Find similar past transactions. Needs an OpenRouter or Ollama key.',
    noun: 'embedding model',
    empty: 'No embedding models yet.'
  }
];

export const EMBEDDING_SWITCH_WARNING =
  'Past transactions were matched using your current model, so switching makes those matches stop working until they are learned again.';

export function defaultSlug(kind: AIModelKind, provider: AIProviderName): string {
  if (kind === 'chat') return AI_PROVIDERS[provider].defaultChatModel;
  if (kind === 'embedding') return AI_PROVIDERS[provider].defaultEmbeddingModel ?? '';
  return AI_PROVIDERS[provider].decisionModel?.slug ?? '';
}

export function defaultEndpoint(kind: AIModelKind, provider: AIProviderName): string {
  return kind === 'decision' ? (AI_PROVIDERS[provider].decisionModel?.endpoint ?? '') : '';
}

export function servesKind(kind: AIModelKind, provider: AIProviderName): boolean {
  if (AI_PROVIDERS[provider].decisionModel) return kind === 'decision';
  return kind !== 'embedding' || !!AI_PROVIDERS[provider].defaultEmbeddingModel;
}

/** Enabled models on enabled keys: the ones the server will actually use. */
export function usableModels(providers: AIProvider[], models: AIModel[]): AIModel[] {
  const enabled = new Set(providers.filter((p) => p.enabled).map((p) => p.id));
  return models.filter((m) => m.enabled && enabled.has(m.providerId));
}

export const llmApi = {
  providers: () => apiClient.get<AIProvider[]>('ai-providers'),
  saveProvider: (provider: AIProviderName, body: { apiKey?: string; baseUrl?: string; enabled?: boolean }) =>
    apiClient.put<AIProvider>(`ai-providers/${provider}`, body),
  deleteProvider: (provider: AIProviderName) => apiClient.delete<void>(`ai-providers/${provider}`),
  setProviderPrivacy: (provider: AIProviderName, privacy: ModelPrivacy) =>
    apiClient.put<AIProvider>(`ai-providers/${provider}/privacy`, { privacy }),
  /** The chat models the provider offers this key. */
  listed: (provider: AIProviderName) => apiClient.get<ListedModel[]>(`ai-providers/${provider}/models`),
  /** Adds models picked from that list, with the prices on it. They aren't tested. */
  addListed: (provider: AIProviderName, slugs: string[]) => apiClient.post<AIModel[]>('ai-models/listed', { provider, slugs }),
  setLimits: (id: string, limits: ModelLimits) => apiClient.put<AIModel>(`ai-models/${id}/limits`, limits),
  models: () => apiClient.get<AIModel[]>('ai-models'),
  createModel: (body: {
    provider: AIProviderName;
    kind: AIModelKind;
    slug: string;
    endpoint?: string;
    makeDefault?: boolean;
  }) => apiClient.post<AIModel>('ai-models', body),
  updateModel: (id: string, body: { slug: string; endpoint?: string }) =>
    apiClient.put<AIModel>(`ai-models/${id}`, body),
  setDefault: (id: string) => apiClient.post<AIModel>(`ai-models/${id}/default`, {}),
  setPricing: (id: string, pricing: AIModelPricing) => apiClient.put<AIModel>(`ai-models/${id}/pricing`, pricing),
  setPrivacy: (id: string, privacy: ModelPrivacy) => apiClient.put<AIModel>(`ai-models/${id}/privacy`, { privacy }),
  setEnabled: (id: string, enabled: boolean) => apiClient.put<AIModel>(`ai-models/${id}/enabled`, { enabled }),
  reorder: (kind: AIModelKind, ids: string[]) => apiClient.put<void>('ai-models/order', { kind, ids }),
  deleteModel: (id: string) => apiClient.delete<void>(`ai-models/${id}`),
  testModel: (id: string) => apiClient.post<AIModelTestResult>(`ai-models/${id}/test`, {})
};

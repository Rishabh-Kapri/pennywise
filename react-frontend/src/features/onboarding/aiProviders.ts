import type { AIProviderName } from './types';

export interface ProviderInfo {
  label: string;
  /** A sensible first chat model for this provider. */
  defaultChatModel: string;
  /** Set only for providers Pennywise can embed with. Must return 1024 dimensions. */
  defaultEmbeddingModel?: string;
  /** Set only for decision-only providers, which fill in the model form. */
  decisionModel?: { slug: string; endpoint: string };
  keyPlaceholder: string;
  keyUrl?: string;
  /** Ollama and Lumo: the user's own server, key optional. */
  selfHosted?: boolean;
  /** Its models can be picked from the provider's own list. */
  listsModels?: boolean;
  /** Example server URL shown in the key form. */
  serverPlaceholder?: string;
}

export const AI_PROVIDERS: Record<AIProviderName, ProviderInfo> = {
  openai: {
    label: 'OpenAI',
    defaultChatModel: 'gpt-4o-mini',
    keyPlaceholder: 'sk-…',
    keyUrl: 'https://platform.openai.com/api-keys',
    listsModels: true,
  },
  anthropic: {
    label: 'Anthropic',
    defaultChatModel: 'claude-haiku-4-5',
    keyPlaceholder: 'sk-ant-…',
    keyUrl: 'https://console.anthropic.com/settings/keys',
    listsModels: true,
  },
  openrouter: {
    label: 'OpenRouter',
    defaultChatModel: 'google/gemini-2.5-flash',
    defaultEmbeddingModel: 'baai/bge-m3',
    keyPlaceholder: 'sk-or-…',
    keyUrl: 'https://openrouter.ai/keys',
    listsModels: true,
  },
  ollama: {
    label: 'Ollama (self-hosted)',
    defaultChatModel: 'gemma4:12b',
    defaultEmbeddingModel: 'bge-m3',
    keyPlaceholder: 'Optional',
    selfHosted: true,
    serverPlaceholder: 'https://ollama.example.com',
    listsModels: true,
  },
  lumo: {
    label: 'Lumo (lumo-tamer)',
    defaultChatModel: 'lumo-max',
    keyPlaceholder: 'Optional',
    selfHosted: true,
    serverPlaceholder: 'https://lumo.example.com',
  },
  typesafe: {
    label: 'TypeSafe (Jev)',
    defaultChatModel: '',
    decisionModel: { slug: 'jev-latest', endpoint: 'https://api.typesafe.ai/v1/systemone' },
    keyPlaceholder: 'Your TypeSafe API key',
    keyUrl: 'https://console.typesafe.ai/keys',
  },
};

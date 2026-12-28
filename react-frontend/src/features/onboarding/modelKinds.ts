import { AI_PROVIDERS } from './aiProviders';
import type { AIModelKind, AIProviderName } from './types';

export interface ModelKindInfo {
  kind: AIModelKind;
  title: string;
  description: string;
  noun: string;
  empty: string;
}

export const MODEL_KINDS: ModelKindInfo[] = [
  {
    kind: 'chat',
    title: 'Chat models',
    description: 'Read bank emails, predict payees and categories, import statements and run the assistant.',
    noun: 'chat model',
    empty: 'No chat models yet. Email import and the assistant need one.',
  },
  {
    kind: 'decision',
    title: 'Decision models',
    description:
      'Small, cheap classification models called through a decisions API, for steps like spotting transactions.',
    noun: 'decision model',
    empty: 'No decision models yet.',
  },
  {
    kind: 'embedding',
    title: 'Embedding models',
    description: 'Turn bank text into vectors, to find similar past transactions. Needs an OpenRouter or Ollama key.',
    noun: 'embedding model',
    empty: 'No embedding models yet. Finding similar past transactions needs one.',
  },
];

export const EMBEDDING_SWITCH_WARNING =
  'Past transactions were matched using your current model, so switching makes those matches stop working until they are learned again.';

/** What a new model of this kind starts with on this key. */
export function defaultSlug(kind: AIModelKind, provider: AIProviderName): string {
  if (kind === 'chat') return AI_PROVIDERS[provider].defaultChatModel;
  if (kind === 'embedding') return AI_PROVIDERS[provider].defaultEmbeddingModel ?? '';
  return AI_PROVIDERS[provider].decisionModel?.slug ?? '';
}

export function defaultEndpoint(kind: AIModelKind, provider: AIProviderName): string {
  return kind === 'decision' ? (AI_PROVIDERS[provider].decisionModel?.endpoint ?? '') : '';
}

/** Keys that can run a model of this kind. */
export function servesKind(kind: AIModelKind, provider: AIProviderName): boolean {
  if (AI_PROVIDERS[provider].decisionModel) return kind === 'decision';
  return kind !== 'embedding' || !!AI_PROVIDERS[provider].defaultEmbeddingModel;
}

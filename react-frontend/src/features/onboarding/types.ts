import type { ModelLimits } from './listedModels';
import type { ModelPrivacy } from './modelPrivacy';

/** Wizard steps in order; mirrors model.OnboardingSteps on the API. */
export const ONBOARDING_STEPS = ['welcome', 'accounts', 'bills', 'ai', 'email', 'assign', 'done'] as const;

export type OnboardingStep = (typeof ONBOARDING_STEPS)[number];

/** budgets.onboarding. An empty step means the wizard hasn't started. */
export interface BudgetOnboarding {
  step?: OnboardingStep | '';
  completedAt?: string;
  skippedSteps?: OnboardingStep[];
  checklistDismissed?: boolean;
  /** When this budget's onboarding import started. It's only offered once. */
  emailsImportedAt?: string;
}

export interface UpdateOnboardingPayload {
  step?: OnboardingStep;
  skippedSteps?: OnboardingStep[];
  checklistDismissed?: boolean;
  emailsImported?: boolean;
}

export type AIProviderName = 'openai' | 'anthropic' | 'openrouter' | 'ollama' | 'lumo' | 'typesafe';

/** A saved key (user_llm_providers row). The key never comes back, only whether one is saved. */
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

/** PUT body. Leave apiKey out to keep the saved key. */
export interface UpsertAIProviderPayload {
  apiKey?: string;
  baseUrl?: string;
  enabled?: boolean;
}

/**
 * chat: a conversational LLM (reading emails, predicting categories, the assistant).
 * decision: a small classification model called through a decisions API at an endpoint the user gives.
 */
export type AIModelKind = 'chat' | 'decision' | 'embedding';

/** A model the user runs with one of their keys (user_llm_models row). */
export interface AIModel extends ModelLimits {
  id: string;
  providerId: string;
  provider: AIProviderName;
  kind: AIModelKind;
  slug: string;
  /**
   * What the user says the model costs, in millionths of a US dollar, for
   * providers that report no cost (TypeSafe, Lumo; OpenAI and Anthropic send
   * tokens without a price). Absent means no price. A provider's own cost
   * always wins.
   */
  pricePerCallMicros?: number;
  priceInputPerMTokMicros?: number;
  priceOutputPerMTokMicros?: number;
  /** Decision models only. */
  endpoint?: string;
  /** What it may be sent, by task: its own rules over its key's. */
  privacy?: ModelPrivacy;
  isDefault: boolean;
  /** A disabled model is kept but never run. */
  enabled: boolean;
  /** Orders the models of a kind, after the default. Lower runs first. */
  priority: number;
  lastVerifiedAt?: string;
  lastError?: string;
}

/** POST /ai-models. The server tests the model before saving it. */
export interface CreateAIModelPayload {
  provider: AIProviderName;
  kind: AIModelKind;
  slug: string;
  endpoint?: string;
  makeDefault?: boolean;
}

/** PUT /ai-models/:id. Tested again before it's saved. */
export interface UpdateAIModelPayload {
  slug: string;
  endpoint?: string;
}

/** PUT /ai-models/:id/pricing. Replaces every price (omitted = cleared) and reprices past calls. */
export type AIModelPricing = Pick<AIModel, 'pricePerCallMicros' | 'priceInputPerMTokMicros' | 'priceOutputPerMTokMicros'>;

export interface AIModelTestResult {
  ok: boolean;
  model?: string;
  error?: string;
  latencyMs: number;
}

/** Models whose key is enabled: the ones the server will actually use. */
export function usableModels(providers: AIProvider[], models: AIModel[], kind?: AIModelKind): AIModel[] {
  const enabled = new Set(providers.filter((p) => p.enabled).map((p) => p.id));
  return models.filter((m) => m.enabled && enabled.has(m.providerId) && (!kind || m.kind === kind));
}

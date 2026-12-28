import type { ModelPrivacy } from './modelPrivacy';
import type { ListedModel, ModelLimits } from './listedModels';
import { apiClient } from '@/utils';
import type {
  AIModel,
  AIModelKind,
  AIModelPricing,
  AIModelTestResult,
  AIProvider,
  AIProviderName,
  BudgetOnboarding,
  CreateAIModelPayload,
  UpdateAIModelPayload,
  UpdateOnboardingPayload,
  UpsertAIProviderPayload,
} from './types';
import { usableModels } from './types';

export const updateOnboarding = (payload: UpdateOnboardingPayload) =>
  apiClient.patch<BudgetOnboarding, UpdateOnboardingPayload>('onboarding', payload);

/** The user's saved keys, one per provider. */
export const fetchAIProviders = () => apiClient.get<AIProvider[]>('ai-providers');

export const saveAIProvider = (provider: AIProviderName, payload: UpsertAIProviderPayload) =>
  apiClient.put<AIProvider, UpsertAIProviderPayload>(`ai-providers/${provider}`, payload);

export const deleteAIProvider = (provider: AIProviderName) => apiClient.delete<void>(`ai-providers/${provider}`);

/** Replaces what every model on the key may be sent, except where a model has its own rule. */
export const setAIProviderPrivacy = (provider: AIProviderName, privacy: ModelPrivacy) =>
  apiClient.put<AIProvider, { privacy: ModelPrivacy }>(`ai-providers/${provider}/privacy`, { privacy });

/** The chat models the provider offers this key. */
export const fetchListedModels = (provider: AIProviderName) =>
  apiClient.get<ListedModel[]>(`ai-providers/${provider}/models`);

/** Adds models picked from that list, with the prices on it. They aren't tested. */
export const addListedModels = (provider: AIProviderName, slugs: string[]) =>
  apiClient.post<AIModel[], { provider: AIProviderName; slugs: string[] }>('ai-models/listed', { provider, slugs });

export const fetchAIModels = () => apiClient.get<AIModel[]>('ai-models');

/** Tests the model (and its endpoint, for decision models) before saving; a failed test is a 422. */
export const createAIModel = (payload: CreateAIModelPayload) =>
  apiClient.post<AIModel, CreateAIModelPayload>('ai-models', payload);

export const updateAIModel = (id: string, payload: UpdateAIModelPayload) =>
  apiClient.put<AIModel, UpdateAIModelPayload>(`ai-models/${id}`, payload);

export const setDefaultAIModel = (id: string) =>
  apiClient.post<AIModel, Record<string, never>>(`ai-models/${id}/default`, {});

export const setAIModelEnabled = (id: string, enabled: boolean) =>
  apiClient.put<AIModel, { enabled: boolean }>(`ai-models/${id}/enabled`, { enabled });

/** Replaces the model's prices; the server reprices its past calls that had no provider cost. */
export const setAIModelPricing = (id: string, pricing: AIModelPricing) =>
  apiClient.put<AIModel, AIModelPricing>(`ai-models/${id}/pricing`, pricing);

/** Replaces the model's token limits; one left out is removed. */
export const setAIModelLimits = (id: string, limits: ModelLimits) =>
  apiClient.put<AIModel, ModelLimits>(`ai-models/${id}/limits`, limits);

/** Replaces what the model may be sent for every task. */
export const setAIModelPrivacy = (id: string, privacy: ModelPrivacy) =>
  apiClient.put<AIModel, { privacy: ModelPrivacy }>(`ai-models/${id}/privacy`, { privacy });

/** ids must list every model of the kind, in the order they should run. */
export const reorderAIModels = (kind: AIModelKind, ids: string[]) =>
  apiClient.put<void, { kind: AIModelKind; ids: string[] }>('ai-models/order', { kind, ids });

export const deleteAIModel = (id: string) => apiClient.delete<void>(`ai-models/${id}`);

export const testAIModel = (id: string) =>
  apiClient.post<AIModelTestResult, Record<string, never>>(`ai-models/${id}/test`, {});

/** Whether the user has a chat model on an enabled key: what email import and the assistant need. */
export const fetchHasChatModel = () =>
  Promise.all([fetchAIProviders(), fetchAIModels()]).then(
    ([providers, models]) => usableModels(providers ?? [], models ?? [], 'chat').length > 0,
  );

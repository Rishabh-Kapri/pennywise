import { AI_PROVIDERS } from '@/features/onboarding/aiProviders';
import type { AIModelKind } from '@/features/onboarding/types';
import type { PipelineAdapter, PipelineModelRef, PipelineStep, PipelineStepChoice } from './types/pipeline.types';

export const KIND_NOUN: Record<AIModelKind, string> = {
  chat: 'chat model',
  decision: 'decision model',
  embedding: 'embedding model',
};

export function adapterOf(step: PipelineStep, id: string): PipelineAdapter | undefined {
  return step.adapters.find((adapter) => adapter.id === id);
}

/** A step is locked when there's nothing to choose: one adapter, no model. */
export function isLocked(step: PipelineStep): boolean {
  const choosable = step.adapters.filter((adapter) => !adapter.unavailable);
  return choosable.length <= 1 && !choosable.some((adapter) => adapter.usesModel);
}

export function providerLabel(model: { provider: PipelineModelRef['provider'] }): string {
  return AI_PROVIDERS[model.provider]?.label ?? model.provider;
}

export function describeChoice(step: PipelineStep, choice: PipelineStepChoice): string {
  const adapter = adapterOf(step, choice.adapter);
  const label = adapter?.label ?? choice.adapter;
  if (!adapter?.usesModel) return label;
  if (!choice.model) return `${label} · no ${KIND_NOUN[adapter.modelKind ?? 'chat']} set up`;
  const fallback = choice.fallback ? ' · falls back to your other models' : '';
  return `${label} · ${choice.model.slug} · your ${providerLabel(choice.model)} key${fallback}`;
}

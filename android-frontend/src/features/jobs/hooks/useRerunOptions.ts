import { useEffect, useState } from 'react';
import { useAppSelector } from '../../../app/hooks';
import { llmApi, usableModels, type AIModel } from '../../ai/llmSetup';
import { fetchPipelines } from '../reviewApi';
import type { PipelineStep } from '../types';

export interface RerunOptions {
  steps: PipelineStep[];
  models: AIModel[];
}

/** What a rerun can pick from. Without them it still runs, on the usual model. */
export function useRerunOptions(): RerunOptions {
  const budgetId = useAppSelector((state) => state.budgets.selectedBudget?.id);
  const [options, setOptions] = useState<RerunOptions>({ steps: [], models: [] });

  useEffect(() => {
    let cancelled = false;
    setOptions({ steps: [], models: [] });
    Promise.all([fetchPipelines(), llmApi.models(), llmApi.providers()])
      .then(([catalog, models, providers]) => {
        if (cancelled) return;
        setOptions({
          steps: catalog.pipelines.find((pipeline) => pipeline.id === 'message')?.steps ?? [],
          models: usableModels(providers, models)
        });
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [budgetId]);

  return options;
}

import { useEffect, useState } from 'react';
import { fetchAIModels } from '@/features/onboarding/api';
import type { AIModel } from '@/features/onboarding/types';
import { fetchPipelines } from '../pipelineApi';
import type { RerunStep } from '../types/job.types';
import type { PipelineStep } from '../types/pipeline.types';

export interface RerunOptions {
  steps: PipelineStep[];
  models: AIModel[];
}

/** The pipeline's steps and the user's models, which a rerun can pick from. */
export function useRerunOptions(enabled: boolean): RerunOptions {
  const [steps, setSteps] = useState<PipelineStep[]>([]);
  const [models, setModels] = useState<AIModel[]>([]);

  useEffect(() => {
    if (!enabled) return;
    fetchPipelines()
      .then((catalog) => setSteps(catalog.pipelines.find((p) => p.id === 'message')?.steps ?? []))
      .catch(() => undefined);
    fetchAIModels()
      .then(setModels)
      .catch(() => undefined);
  }, [enabled]);

  return { steps, models };
}

export type Rerun = ReturnType<typeof useRerun>;

/** Where one rerun starts, and on which model. */
export function useRerun({ steps, models }: RerunOptions) {
  const [step, setStep] = useState<RerunStep>('predict');
  const [modelId, setModelId] = useState('');

  // The adapter the budget runs the step with, which a picked model runs on.
  const pipelineStep = steps.find((s) => s.id === step);
  const adapter = pipelineStep?.adapters.find((a) => a.id === pipelineStep.effective.adapter);

  return {
    step,
    modelId,
    setModelId,
    setStep: (next: RerunStep) => {
      setStep(next);
      setModelId('');
    },
    models: adapter?.usesModel ? models.filter((m) => m.enabled && m.kind === adapter.modelKind) : [],
    /** What to ask the API for. Without a picked model the step keeps its usual one. */
    choice: { from: step, ...(modelId && adapter ? { adapter: adapter.id, modelId } : {}) },
  };
}

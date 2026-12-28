import { apiClient } from '@/utils/api';
import type {
  PipelineCatalog,
  PipelineId,
  PipelineStep,
  PipelineStepId,
  UpdatePipelineStepPayload,
} from './types/pipeline.types';

export const fetchPipelines = () => apiClient.get<PipelineCatalog>('pipelines');

const stepPath = (pipeline: PipelineId, step: PipelineStepId) =>
  `pipelines/${encodeURIComponent(pipeline)}/steps/${encodeURIComponent(step)}`;

/** Deletes the budget's override, so the step follows the default again. */
export const resetPipelineStep = (pipeline: PipelineId, step: PipelineStepId) =>
  apiClient.delete<PipelineStep>(stepPath(pipeline, step));

/** Stores what differs from the default. Nothing different is the same as no override. */
export const savePipelineStep = (
  pipeline: PipelineId,
  step: PipelineStepId,
  settings: Required<UpdatePipelineStepPayload>,
) =>
  Object.values(settings).every((value) => value === null)
    ? resetPipelineStep(pipeline, step)
    : apiClient.put<PipelineStep, UpdatePipelineStepPayload>(stepPath(pipeline, step), settings);

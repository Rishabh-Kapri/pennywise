import { useCallback, useEffect, useState } from 'react';
import { Warning } from '@phosphor-icons/react';
import { useSearchParams } from 'react-router-dom';
import { fetchAIModels, fetchAIProviders } from '@/features/onboarding/api';
import { usableModels, type AIModel } from '@/features/onboarding/types';
import { errorMessage } from '@/utils';
import { ApiError } from '@/utils/api';
import { fetchPipelines } from '../pipelineApi';
import type { PipelineCatalog, PipelineId, PipelineStep } from '../types/pipeline.types';
import { PipelineStepRow } from './PipelineStepRow';
import parts from './JobParts.module.css';
import styles from './PipelineView.module.css';

/**
 * Every system pipeline for this budget (messages today; statements, PDFs and
 * background agents later). Pick one to see its steps in order and change
 * them. Only changed fields are stored, so steps nobody edited keep following
 * the system default as it changes.
 */
export function PipelineView() {
  const [catalog, setCatalog] = useState<PipelineCatalog | null>(null);
  const [models, setModels] = useState<AIModel[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [searchParams, setSearchParams] = useSearchParams();

  const load = useCallback(async () => {
    try {
      const [loaded, keys, aiModels] = await Promise.all([fetchPipelines(), fetchAIProviders(), fetchAIModels()]);
      setCatalog(loaded);
      setModels(usableModels(keys ?? [], aiModels ?? []));
      setError(null);
    } catch (err) {
      setError(
        err instanceof ApiError && err.status === 404
          ? "This server doesn't support pipeline settings yet."
          : errorMessage(err, "Couldn't load the pipelines."),
      );
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  if (error) return <div className={parts.empty}>{error}</div>;
  if (!catalog) return <div className={parts.empty}>Loading pipelines…</div>;
  if (catalog.pipelines.length === 0) return <div className={parts.empty}>No pipelines on this server.</div>;

  const selected = catalog.pipelines.find((p) => p.id === searchParams.get('pipeline')) ?? catalog.pipelines[0];

  const selectPipeline = (id: PipelineId) => {
    setEditingId(null);
    setSearchParams(
      (params) => {
        params.set('pipeline', id);
        return params;
      },
      { replace: true },
    );
  };

  const replaceStep = (updated: PipelineStep) =>
    setCatalog((current) =>
      current
        ? {
            ...current,
            pipelines: current.pipelines.map((p) =>
              p.id === selected.id ? { ...p, steps: p.steps.map((s) => (s.id === updated.id ? updated : s)) } : p,
            ),
          }
        : current,
    );

  const changedIn = (steps: PipelineStep[]) => steps.filter((step) => step.override).length;
  const changedCount = changedIn(selected.steps);

  return (
    <div className={styles.root}>
      <div className={styles.pipelines} role="tablist" aria-label="Pipelines">
        {catalog.pipelines.map((p) => {
          const changed = changedIn(p.steps);
          const warned = p.steps.some((step) => step.warning);
          return (
            <button
              key={p.id}
              type="button"
              role="tab"
              aria-selected={p.id === selected.id}
              className={`${styles.pipelineCard} ${p.id === selected.id ? styles.pipelineCardOn : ''}`}
              onClick={() => selectPipeline(p.id)}
            >
              <span className={styles.pipelineName}>
                {p.label}
                {warned && <Warning size={14} weight="fill" className={styles.warnIcon} />}
              </span>
              <span className={styles.pipelineMeta}>
                {p.steps.length} steps{changed > 0 && ` · ${changed} changed`}
              </span>
            </button>
          );
        })}
      </div>

      <p className={styles.intro}>
        {selected.description} Steps run in this order, and changes apply to what this budget processes next.
        {changedCount > 0 &&
          ` ${changedCount} ${changedCount === 1 ? 'step differs' : 'steps differ'} from the default.`}
      </p>
      <ol className={styles.steps}>
        {selected.steps.map((step, index) => (
          <PipelineStepRow
            key={`${selected.id}:${step.id}`}
            index={index}
            step={step}
            pipelineId={selected.id}
            defaults={catalog.defaults ?? {}}
            models={models}
            editing={editingId === step.id}
            onEdit={() => setEditingId(step.id)}
            onClose={() => setEditingId(null)}
            onSaved={replaceStep}
          />
        ))}
      </ol>
      <p className={styles.footnote}>
        {selected.label} pipeline, version {selected.version}
      </p>
    </div>
  );
}

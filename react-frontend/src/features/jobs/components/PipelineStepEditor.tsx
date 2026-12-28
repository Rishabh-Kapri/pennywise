import { useState, type FormEvent } from 'react';
import { ArrowCounterClockwise } from '@phosphor-icons/react';
import { Link } from 'react-router-dom';
import { Button } from '@/components/common';
import { SearchSelect } from '@/components/common/pickers/SearchSelect';
import type { AIModel } from '@/features/onboarding/types';
import { KIND_NOUN, adapterOf, providerLabel } from '../pipelineText';
import type { PipelineCatalog, PipelineStep, UpdatePipelineStepPayload } from '../types/pipeline.types';
import parts from './JobParts.module.css';
import styles from './PipelineStepEditor.module.css';

interface Props {
  step: PipelineStep;
  defaults: PipelineCatalog['defaults'];
  /** The user's models on enabled keys. */
  models: AIModel[];
  saving: boolean;
  onSave: (settings: Required<UpdatePipelineStepPayload>) => void;
  onCancel: () => void;
  /** Left out when the step already follows the default. */
  onReset?: () => void;
}

/** How a step runs, on which model, and whether other models may stand in for it. */
export function PipelineStepEditor({ step, defaults, models, saving, onSave, onCancel, onReset }: Props) {
  const [form, setForm] = useState({
    adapter: step.override?.adapter ?? step.defaultAdapter,
    /** '' = the user's default model of the adapter's kind. */
    modelId: step.override?.modelId ?? '',
    fallback: step.override?.fallback ?? step.fallback ?? false,
  });
  const chosenAdapter = adapterOf(step, form.adapter);
  const kind = chosenAdapter?.modelKind;
  const choices = kind ? models.filter((m) => m.kind === kind) : [];
  const kindDefault = kind ? defaults[kind] : undefined;

  const modelItems = [
    { id: '', name: 'Your default', trailing: kindDefault ? kindDefault.slug : 'none set up' },
    ...choices.map((m) => ({ id: m.id, name: m.slug, trailing: `${providerLabel(m)} key` })),
  ];

  const defaultText = kindDefault
    ? `Your default (${kindDefault.slug} · ${providerLabel(kindDefault)})`
    : 'Your default (none set up)';

  const submit = (event: FormEvent) => {
    event.preventDefault();
    const usesModel = !!chosenAdapter?.usesModel;
    onSave({
      adapter: form.adapter === step.defaultAdapter ? null : form.adapter,
      // A model of another kind can't carry over when the adapter changes.
      modelId: usesModel && choices.some((m) => m.id === form.modelId) ? form.modelId : null,
      fallback: usesModel && form.fallback !== (step.fallback ?? false) ? form.fallback : null,
      // turning a step on or off is its own switch; editing keeps what it is
      enabled: step.override?.enabled ?? null,
    });
  };

  return (
    <form className={styles.editor} onSubmit={submit}>
      {step.adapters.length > 1 && (
        <fieldset className={styles.adapters}>
          <legend className={styles.fieldLabel}>How it runs</legend>
          {step.adapters.map((adapter) => (
            <label
              key={adapter.id}
              className={`${styles.adapter} ${adapter.unavailable ? styles.adapterOff : ''}`}
            >
              <input
                type="radio"
                name={`adapter-${step.id}`}
                value={adapter.id}
                checked={form.adapter === adapter.id}
                disabled={adapter.unavailable}
                onChange={() => setForm({ ...form, adapter: adapter.id, modelId: '' })}
              />
              <span className={styles.adapterText}>
                <span className={styles.adapterLabel}>
                  {adapter.label}
                  {adapter.id === step.defaultAdapter && <span className={parts.muted}> · default</span>}
                  {adapter.unavailable && <span className={parts.muted}> · coming later</span>}
                </span>
                <span className={parts.muted}>
                  {adapter.description}
                  {adapter.modelKind && ` Uses a ${KIND_NOUN[adapter.modelKind]}.`}
                </span>
              </span>
            </label>
          ))}
        </fieldset>
      )}

      {chosenAdapter?.usesModel &&
        kind &&
        (choices.length === 0 ? (
          <p className={styles.notice}>
            This needs a {KIND_NOUN[kind]}, and none is set up.{' '}
            <Link to="/settings?section=ai">Add one in Settings → AI</Link>.
          </p>
        ) : (
          <div className={styles.modelFields}>
            <div className={styles.field}>
              <span className={styles.fieldLabel}>{kind === 'chat' ? 'Chat model' : 'Decision model'}</span>
              <SearchSelect
                variant="form"
                value={modelItems.find((item) => item.id === form.modelId)?.name ?? defaultText}
                items={modelItems}
                placeholder="Your default"
                emptyText="No models match"
                onSelect={(item) => setForm({ ...form, modelId: item.id })}
              />
              <span className={styles.hint}>
                Only your {KIND_NOUN[kind]}s are listed. Add others in Settings → AI.
              </span>
            </div>
            <label className={styles.check}>
              <input
                type="checkbox"
                checked={form.fallback}
                onChange={(event) => setForm({ ...form, fallback: event.target.checked })}
              />
              <span>
                If this model fails, try my other {KIND_NOUN[kind]}s
                <span className={styles.hint}>In the order set in Settings → AI. Cloud models never see the whole message or statement.</span>
              </span>
            </label>
          </div>
        ))}

      <div className={styles.editorActions}>
        <Button variant="primary" type="submit" disabled={saving}>
          Save
        </Button>
        <Button variant="secondary" disabled={saving} onClick={onCancel}>
          Cancel
        </Button>
        {onReset && (
          <Button variant="secondary" className={styles.reset} disabled={saving} onClick={onReset}>
            <ArrowCounterClockwise size={16} />
            Reset to default
          </Button>
        )}
      </div>
    </form>
  );
}

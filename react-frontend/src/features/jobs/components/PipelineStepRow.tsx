import { Lock, PencilSimple, Warning } from '@phosphor-icons/react';
import { AnimatePresence, motion } from 'framer-motion';
import { Button, Pill } from '@/components/common';
import type { AIModel } from '@/features/onboarding/types';
import { useAttempt } from '@/hooks/useAttempt';
import { toast } from '@/utils';
import { resetPipelineStep, savePipelineStep } from '../pipelineApi';
import { describeChoice, isLocked } from '../pipelineText';
import type { PipelineCatalog, PipelineId, PipelineStep, UpdatePipelineStepPayload } from '../types/pipeline.types';
import { EASE_OUT } from './motion';
import { PipelineStepEditor } from './PipelineStepEditor';
import styles from './PipelineStepRow.module.css';

interface Props {
  index: number;
  step: PipelineStep;
  pipelineId: PipelineId;
  defaults: PipelineCatalog['defaults'];
  /** The user's models on enabled keys. */
  models: AIModel[];
  editing: boolean;
  onEdit: () => void;
  onClose: () => void;
  onSaved: (step: PipelineStep) => void;
}

export function PipelineStepRow({ index, step, pipelineId, defaults, models, editing, onEdit, onClose, onSaved }: Props) {
  const [saving, attempt] = useAttempt();
  const locked = isLocked(step);
  const changed = step.override !== null;
  const on = step.effective.enabled !== false;

  const save = (settings: Required<UpdatePipelineStepPayload>) =>
    attempt(`Could not update ${step.label}`, async () => {
      onSaved(await savePipelineStep(pipelineId, step.id, settings));
      onClose();
      toast.success(`${step.label} updated`, { description: 'New messages will use it.' });
    });

  const reset = () =>
    attempt(`Could not reset ${step.label}`, async () => {
      onSaved(await resetPipelineStep(pipelineId, step.id));
      onClose();
      toast.success(`${step.label} reset`, { description: 'It follows the default again.' });
    });

  // An optional step's switch saves at once, keeping the step's other choices.
  const setEnabled = (turnOn: boolean) =>
    attempt(`Could not turn ${step.label} ${turnOn ? 'on' : 'off'}`, async () => {
      const settings = {
        adapter: step.override?.adapter ?? null,
        modelId: step.override?.modelId ?? null,
        fallback: step.override?.fallback ?? null,
        enabled: turnOn ? null : false,
      };
      onSaved(await savePipelineStep(pipelineId, step.id, settings));
      toast.success(turnOn ? `${step.label} turned on` : `${step.label} turned off`, {
        description: turnOn ? 'It runs again from the next item.' : step.whenOff,
      });
    });

  return (
    <li className={`${styles.step} ${on ? '' : styles.stepOff}`}>
      <div className={styles.stepHead}>
        <span className={`${styles.number} ${locked || !on ? styles.numberLocked : ''}`}>{index + 1}</span>
        <div className={styles.stepText}>
          <span className={styles.stepTitle}>
            {step.label}
            {changed && <Pill>Changed</Pill>}
          </span>
          <span className={styles.stepDescription}>{step.description}</span>
          {on ? (
            <span className={styles.choice}>{describeChoice(step, step.effective)}</span>
          ) : (
            <span className={styles.choice}>Turned off. {step.whenOff}</span>
          )}
          {on && step.warning && (
            <span className={styles.warning}>
              <Warning size={14} weight="fill" />
              {step.warning}
            </span>
          )}
        </div>
        {step.optional && (
          <label className={styles.toggle} title={on ? `Turn ${step.label} off` : `Turn ${step.label} on`}>
            <input
              type="checkbox"
              role="switch"
              checked={on}
              disabled={saving}
              aria-label={`Run ${step.label}`}
              onChange={(event) => void setEnabled(event.target.checked)}
            />
            <span className={styles.toggleTrack} aria-hidden="true">
              <span className={styles.toggleThumb} />
            </span>
            <span className={styles.toggleText}>{on ? 'On' : 'Off'}</span>
          </label>
        )}
        {!on || (locked && step.optional) ? null : locked ? (
          <span className={styles.locked} title="This step has nothing to choose.">
            <Lock size={14} />
            Fixed
          </span>
        ) : (
          !editing && (
            <Button variant="secondary" onClick={onEdit}>
              <PencilSimple size={16} />
              Edit
            </Button>
          )
        )}
      </div>

      <AnimatePresence initial={false}>
        {editing && (
          <motion.div
            className={styles.editorWrap}
            initial={{ height: 0, opacity: 0 }}
            animate={{ height: 'auto', opacity: 1 }}
            exit={{ height: 0, opacity: 0 }}
            transition={{ duration: 0.2, ease: EASE_OUT }}
          >
            <PipelineStepEditor
              step={step}
              defaults={defaults}
              models={models}
              saving={saving}
              onSave={save}
              onCancel={onClose}
              onReset={changed ? reset : undefined}
            />
          </motion.div>
        )}
      </AnimatePresence>
    </li>
  );
}

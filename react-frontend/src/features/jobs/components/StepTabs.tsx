import { Check, CircleNotch, Minus, X } from '@phosphor-icons/react';
import type { MessageStep, StepState } from '../jobTree';
import parts from './JobParts.module.css';
import styles from './StepTabs.module.css';

const STATE_WORDS: Record<StepState, string> = {
  done: 'done',
  running: 'running',
  queued: 'waiting to run',
  retrying: 'trying again',
  failed: 'failed',
  stopped: 'stopped here',
  skipped: 'skipped',
  pending: 'not run',
};

function StepMark({ state, number }: { state: StepState; number: number }) {
  if (state === 'running' || state === 'retrying') return <CircleNotch size={14} className={parts.spin} />;
  if (state === 'failed') return <X size={13} weight="bold" />;
  if (state === 'skipped') return <Minus size={13} weight="bold" />;
  if (state === 'done') return <Check size={13} weight="bold" />;
  return number;
}

/** A pipeline's steps across the top of what it worked on. Picking one shows what was known by then. */
export function StepTabs({
  steps,
  selected,
  onSelect,
  label,
}: {
  steps: MessageStep[];
  selected?: number;
  /** Left out when the steps have nothing to show one by one. */
  onSelect?: (index: number) => void;
  label: string;
}) {
  return (
    <ol className={styles.steps} aria-label={label} style={{ gridTemplateColumns: `repeat(${steps.length}, minmax(0, 1fr))` }}>
      {steps.map((step, i) => {
        const words = (
          <>
            <span className={styles.mark}>
              <StepMark state={step.state} number={i + 1} />
            </span>
            <span className={styles.name}>{step.label}</span>
            <span className={styles.srOnly}>, {STATE_WORDS[step.state]}</span>
          </>
        );
        return (
          <li key={step.label} data-state={step.state}>
            {onSelect ? (
              <button type="button" className={styles.step} aria-pressed={selected === i} disabled={!step.job && step.state !== 'skipped'} onClick={() => onSelect(i)}>
                {words}
              </button>
            ) : (
              <span className={styles.step}>{words}</span>
            )}
          </li>
        );
      })}
    </ol>
  );
}

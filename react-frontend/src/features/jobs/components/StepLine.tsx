import { motion } from 'framer-motion';
import type { MessageStep } from '../jobTree';
import { EASE_OUT } from './motion';
import styles from './StepLine.module.css';

/** One stroke of a step icon, drawn in when the step reaches this state. */
function DrawnPath({ d, delay }: { d: string; delay: number }) {
  return (
    <motion.path
      d={d}
      fill="none"
      stroke="currentColor"
      strokeWidth={2.5}
      strokeLinecap="round"
      strokeLinejoin="round"
      initial={{ pathLength: 0 }}
      animate={{ pathLength: 1 }}
      transition={{ duration: 0.3, delay, ease: 'easeOut' }}
    />
  );
}

function StepNode({ state, index }: { state: MessageStep['state']; index: number }) {
  const delay = index * 0.07;
  const settled = ['done', 'failed', 'stopped', 'skipped'].includes(state);
  return (
    <motion.span
      key={state}
      className={styles.node}
      initial={settled ? { scale: 0.5, opacity: 0 } : false}
      animate={{ scale: 1, opacity: 1 }}
      transition={{ type: 'spring', stiffness: 420, damping: 22, delay }}
    >
      {settled && (
        <svg viewBox="0 0 16 16" width={12} height={12} aria-hidden>
          {state === 'done' && <DrawnPath d="M3.5 8.5 6.8 11.5 12.5 4.8" delay={delay + 0.08} />}
          {state === 'skipped' && <DrawnPath d="M4 8H12" delay={delay + 0.08} />}
          {(state === 'failed' || state === 'stopped') && (
            <>
              <DrawnPath d="M4.5 4.5 11.5 11.5" delay={delay + 0.08} />
              <DrawnPath d="M11.5 4.5 4.5 11.5" delay={delay + 0.2} />
            </>
          )}
        </svg>
      )}
    </motion.span>
  );
}

/** The pipeline as one track: it fills to the current step, and a light runs on from there. */
export function StepLine({ steps }: { steps: MessageStep[] }) {
  const reached = steps.reduce((last, step, index) => (['pending', 'queued'].includes(step.state) ? last : index), 0);
  const working = steps.findIndex((step) => step.state === 'running' || step.state === 'retrying');
  const hasStopped = steps.some((step) => step.state === 'failed' || step.state === 'stopped');
  const share = 100 / steps.length;

  return (
    <ol className={styles.track} style={{ gridTemplateColumns: `repeat(${steps.length}, minmax(0, 1fr))` }}>
      <li aria-hidden className={styles.rail} style={{ left: `${share / 2}%`, right: `${share / 2}%` }}>
        <motion.span
          className={`${styles.railFill} ${hasStopped ? styles.railFillStopped : ''}`}
          initial={{ scaleX: 0 }}
          animate={{ scaleX: reached / (steps.length - 1) }}
          transition={{ duration: 0.5, ease: EASE_OUT }}
        />
      </li>
      {working >= 0 && working < steps.length - 1 && (
        <li aria-hidden className={styles.comet} style={{ left: `${share * (working + 0.5)}%`, width: `${share}%` }} />
      )}
      {steps.map((step, index) => (
        <li key={step.label} className={`${styles.step} ${styles[`step_${step.state}`]}`}>
          <StepNode state={step.state} index={index} />
          <span className={styles.stepLabel}>{step.label}</span>
        </li>
      ))}
    </ol>
  );
}

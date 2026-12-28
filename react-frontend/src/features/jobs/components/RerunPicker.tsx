import { Select } from '@/components/common';
import type { Rerun } from '../hooks/useRerun';
import type { RerunStep } from '../types/job.types';

const RERUN_STEPS: { id: RerunStep; label: string }[] = [
  { id: 'check', label: 'From the start' },
  { id: 'extract', label: 'From reading the details' },
  { id: 'predict', label: 'From picking the category' },
];

/** Where to start again from, and which of the user's models runs that step this time. */
export function RerunPicker({ rerun }: { rerun: Rerun }) {
  return (
    <>
      <Select
        aria-label="Run again from"
        value={rerun.step}
        onChange={(event) => rerun.setStep(event.target.value as RerunStep)}>
        {RERUN_STEPS.map((s) => (
          <option key={s.id} value={s.id}>
            {s.label}
          </option>
        ))}
      </Select>
      {rerun.models.length > 0 && (
        <Select aria-label="Model" value={rerun.modelId} onChange={(event) => rerun.setModelId(event.target.value)}>
          <option value="">Usual model</option>
          {rerun.models.map((m) => (
            <option key={m.id} value={m.id}>
              {m.slug}
            </option>
          ))}
        </Select>
      )}
    </>
  );
}

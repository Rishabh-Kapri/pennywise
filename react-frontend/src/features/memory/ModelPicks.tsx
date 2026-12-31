import { Select } from '@/components/common';
import { privacyRule } from '@/features/onboarding/modelPrivacy';
import type { AIModel } from '@/features/onboarding/types';
import type { PickDef } from './tryOut';
import styles from './TryItOut.module.css';

/** The options of one step: a model, or a model and a way to use it. Values are "model" or "model/adapter". */
function options({ kinds, task, ways }: PickDef, models: AIModel[]) {
  const fits = models.filter((m) => kinds.includes(m.kind) && !(task && privacyRule(m, m.privacy, task).mode === 'off'));
  if (!ways) return fits.map((m) => ({ value: m.id, label: m.slug }));
  return fits.flatMap((m) => ways.map((way) => ({ value: `${m.id}/${way.adapter}`, label: `${m.slug}, from ${way.label}` })));
}

export function ModelPicks({
  picks,
  models,
  picked,
  onPick,
}: {
  picks: PickDef[];
  models: AIModel[];
  picked: Record<string, string>;
  onPick: (step: string, value: string) => void;
}) {
  return (
    <div className={styles.models}>
      {picks.map((pick) => (
        <label key={pick.step}>
          <span>{pick.label}</span>
          <Select value={picked[pick.step] ?? ''} onChange={(e) => onPick(pick.step, e.target.value)}>
            <option value="">Your usual model</option>
            {options(pick, models).map(({ value, label }) => (
              <option key={value} value={value}>
                {label}
              </option>
            ))}
          </Select>
        </label>
      ))}
    </div>
  );
}

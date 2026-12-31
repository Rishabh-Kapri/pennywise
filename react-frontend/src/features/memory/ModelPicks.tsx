import { Select } from '@/components/common';
import type { AIModel } from '@/features/onboarding/types';
import { modelOptions, type PickDef } from './tryOut';
import styles from './TryItOut.module.css';

export function ModelPicks({
  picks,
  models,
  picked,
  showAll,
  onPick,
}: {
  picks: PickDef[];
  models: AIModel[];
  picked: Record<string, string>;
  /** Cloud models may be picked for what they are kept from. */
  showAll: boolean;
  onPick: (step: string, value: string) => void;
}) {
  return (
    <div className={styles.models}>
      {picks.map((pick) => (
        <label key={pick.step}>
          <span>{pick.label}</span>
          <Select value={picked[pick.step] ?? ''} onChange={(e) => onPick(pick.step, e.target.value)}>
            <option value="">Your usual model</option>
            {modelOptions(pick, models, showAll).map(({ value, label }) => (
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

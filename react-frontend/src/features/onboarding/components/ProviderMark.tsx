import type { AIProviderName } from '../types';
import styles from './AIList.module.css';

/** Two-letter marks so a row says which key it uses at a glance. */
const MARKS: Record<AIProviderName, string> = {
  openai: 'OA',
  anthropic: 'An',
  openrouter: 'OR',
  ollama: 'Ol',
  lumo: 'Lu',
  typesafe: 'TS',
};

export function ProviderMark({ provider, small }: { provider: AIProviderName; small?: boolean }) {
  return (
    <span className={`${styles.mark} ${small ? styles.markSmall : ''}`} data-provider={provider} aria-hidden="true">
      {MARKS[provider]}
    </span>
  );
}

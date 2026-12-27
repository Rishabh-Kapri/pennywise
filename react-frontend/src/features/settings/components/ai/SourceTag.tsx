import { SOURCES, type PredictionSource } from './predictions';
import styles from './SourceTag.module.css';

/** Coloured by the source, through the `data-source` rules in AISettings.module.css. */
export function SourceDot({ source }: { source: PredictionSource }) {
  return <span className={styles.dot} data-source={source} aria-hidden="true" />;
}

export function SourceTag({ source }: { source: PredictionSource }) {
  return (
    <span className={styles.tag}>
      <SourceDot source={source} />
      {SOURCES.find(({ id }) => id === source)?.label}
    </span>
  );
}

import styles from './Horizon.module.css';

/**
 * The logo as a place. The sun comes up as you scroll to it, or, given `risen`,
 * waits on the skyline until that's true.
 */
export function Horizon({ risen }: { risen?: boolean }) {
  return (
    <svg className={styles.horizon} data-risen={risen} viewBox="0 0 1200 330" aria-hidden="true">
      <defs>
        <clipPath id="home-sky">
          <rect width="1200" height="214" />
        </clipPath>
      </defs>
      <g clipPath="url(#home-sky)">
        <circle className={styles.sun} cx="600" cy="214" r="150" />
      </g>
      {risen === undefined ? (
        <rect className={styles.edge} y="213" width="1200" height="1" />
      ) : (
        <rect className={styles.edge} x="-3000" y="213" width="7200" height="2.5" /> // drawn small, across the whole page
      )}
      {[258, 182, 108, 44].map((w, i) => (
        <rect key={w} className={styles.line} x={600 - w / 2} y={234 + i * 24} width={w} height="10" rx="5" />
      ))}
    </svg>
  );
}

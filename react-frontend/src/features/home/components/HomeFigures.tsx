import styles from './HomeFigures.module.css';

/** Line drawings that share the logo's parts: an envelope, a horizon and reflection lines. */

export function ReflectionFigure() {
  return (
    <svg viewBox="0 0 300 220" className={styles.figure} aria-hidden="true">
      {[0, 1, 2].map((i) => (
        <g key={i} transform={`translate(${106 + i * 6} ${12 + i * 26})`} opacity={0.3 + i * 0.35}>
          <rect width={88 - i * 12} height={58 - i * 6} rx="9" className={styles.paper} />
          <path d={`M${10 - i} ${15 - i}L${44 - i * 6} ${36 - i * 4}L${78 - i * 11} ${15 - i}`} />
        </g>
      ))}
      <path d="M20 134H280" className={styles.strong} />
      {[150, 108, 66, 26].map((w, i) => (
        <rect key={w} x={150 - w / 2} y={146 + i * 17} width={w} height="7" rx="3.5" className={styles.bar} />
      ))}
    </svg>
  );
}

export function StackFigure() {
  const tile = (y: number) => `M150 ${y}L246 ${y + 46}L150 ${y + 92}L54 ${y + 46}Z`;
  const side = (y: number) => `M54 ${y + 46}V${y + 64}L150 ${y + 110}L246 ${y + 64}V${y + 46}`;
  return (
    <svg viewBox="0 0 300 220" className={styles.figure} aria-hidden="true">
      {[104, 56, 8].map((y, i) => (
        <g key={y}>
          <path d={`${side(y)}L150 ${y + 92}Z`} className={styles.paper} />
          <path d={tile(y)} className={i === 2 ? styles.lit : styles.paper} />
          <circle cx="76" cy={y + 66} r="2.5" className={styles.dot} />
          <circle cx="88" cy={y + 72} r="2.5" className={styles.dot} />
        </g>
      ))}
    </svg>
  );
}

export function AliasFigure() {
  return (
    <svg viewBox="0 0 300 220" className={styles.figure} aria-hidden="true">
      <rect x="20" y="22" width="150" height="176" rx="12" />
      {[48, 70, 114, 136, 158].map((y, i) => (
        <rect key={y} x="38" y={y} width={[92, 112, 104, 70, 96][i]} height="7" rx="3.5" className={styles.faint} />
      ))}
      <rect x="38" y="88" width="66" height="14" rx="7" className={styles.bar} />
      <path d="M104 95H176" className={styles.dashed} />
      <rect x="176" y="70" width="104" height="50" rx="12" className={styles.lit} />
      {[0, 1, 2, 3, 4, 5].map((i) => (
        <circle key={i} cx={196 + i * 13} cy="95" r="3.5" className={styles.dot} />
      ))}
    </svg>
  );
}

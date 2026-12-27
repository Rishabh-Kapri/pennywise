import { Link } from 'react-router-dom';
import styles from './Brand.module.css';

export function Brand() {
  return (
    <Link to="/" className={styles.brand} aria-label="Pennywise home">
      <img src="/logo-mark.svg" alt="" width={26} height={26} />
      Pennywise
    </Link>
  );
}

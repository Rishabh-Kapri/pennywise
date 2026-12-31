import { ArrowClockwise, ArrowUpRight } from '@phosphor-icons/react';
import { Link, type LinkProps } from 'react-router-dom';
import { Button, Skeleton, buttonClassName } from '@/components/common';
import styles from './Dashboard.module.css';

export function More({ children, ...props }: LinkProps) {
  return (
    <Link {...props} className={buttonClassName({ variant: 'link' })}>
      {children} <ArrowUpRight size={14} aria-hidden />
    </Link>
  );
}

interface PendingProps {
  failed: boolean;
  label: string;
  retry: () => void;
  height?: number;
}

export function Pending({ failed, label, retry, height = 150 }: PendingProps) {
  if (!failed) return <Skeleton variant="rectangular" height={height} className={styles.skeleton} />;
  return (
    <div role="alert" className={styles.error}>
      Couldn’t load {label}.
      <Button variant="secondary" size="sm" onClick={retry}>
        <ArrowClockwise size={14} /> Retry
      </Button>
    </div>
  );
}

import type { ReactNode } from 'react';
import { Button, type ButtonProps } from './Button';

interface IconButtonProps extends Omit<ButtonProps, 'iconOnly' | 'children' | 'aria-label'> {
  icon: ReactNode;
  /** What the button does, for screen readers. */
  label: string;
}

/** A square button holding only an icon. */
export function IconButton({ icon, label, variant = 'ghost', ...rest }: IconButtonProps) {
  return (
    <Button variant={variant} iconOnly aria-label={label} {...rest}>
      {icon}
    </Button>
  );
}

import type { ReactNode } from 'react';
import { useCanEdit } from './useCanEdit';

export function EditOnly({ children }: { children: ReactNode }) {
  return useCanEdit() ? children : null;
}

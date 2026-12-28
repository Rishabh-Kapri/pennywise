import { createContext, useContext, type ReactNode } from 'react';

/**
 * The side panel beside the page, which a page can fill. `Layout` provides both
 * contexts; the setter has its own so a page that fills the panel doesn't
 * re-render when it changes.
 */
export const SidePanelSetterContext = createContext<((content: ReactNode) => void) | null>(null);
export const SidePanelContentContext = createContext<ReactNode>(null);

export function useSidePanel() {
  const setSidePanelContent = useContext(SidePanelSetterContext);
  if (!setSidePanelContent) throw new Error('the side panel is only available inside Layout');
  return { setSidePanelContent };
}

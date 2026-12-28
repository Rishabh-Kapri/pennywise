import { useCallback, useEffect, useState } from 'react';
import { attempt } from '@/utils';
import { fetchAIModels, fetchAIProviders } from '../api';
import type { AIModel, AIProvider } from '../types';

export interface AISetup {
  providers: AIProvider[];
  models: AIModel[];
}

/** The user's saved keys and models. `onChange` gets them whenever they load, and must be stable. */
export function useAISetup(onChange?: (setup: AISetup) => void) {
  const [setup, setSetup] = useState<AISetup>({ providers: [], models: [] });
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    await attempt('Could not load your AI setup', async () => {
      const [keys, list] = await Promise.all([fetchAIProviders(), fetchAIModels()]);
      const loaded = { providers: keys ?? [], models: list ?? [] };
      setSetup(loaded);
      onChange?.(loaded);
    });
    setLoading(false);
  }, [onChange]);

  useEffect(() => {
    load();
  }, [load]);

  return { ...setup, loading, load };
}

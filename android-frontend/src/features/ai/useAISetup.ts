import { useCallback, useEffect, useState } from 'react';
import { Alert } from 'react-native';
import { errorText } from '../../utils/errors';
import { AI_PROVIDERS, llmApi, type AIModel, type AIModelTestResult, type AIProvider, type AIProviderName } from './llmSetup';

export type AISetup = ReturnType<typeof useAISetup>;

/** "OpenRouter key", for the user's key at a provider; nothing without one. */
export function keyLabel(providers: AIProvider[], name: AIProviderName | '') {
  const key = providers.find((p) => p.provider === name);
  return key ? `${AI_PROVIDERS[key.provider].label} key${key.enabled ? '' : ' (disabled)'}` : undefined;
}

/** The user's keys and models, with changing and testing them. */
export function useAISetup() {
  const [providers, setProviders] = useState<AIProvider[]>([]);
  const [models, setModels] = useState<AIModel[]>([]);
  const [loading, setLoading] = useState(true);
  const [testing, setTesting] = useState<string | null>(null);
  const [results, setResults] = useState<Record<string, AIModelTestResult>>({});

  const load = useCallback(async () => {
    try {
      const [keys, list] = await Promise.all([llmApi.providers(), llmApi.models()]);
      setProviders(keys ?? []);
      setModels(list ?? []);
    } catch (err) {
      Alert.alert('Could not load your AI setup', errorText(err, 'Try again.'));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  /** Runs one change, reloads, and reports a failure. */
  const act = async (failure: string, change: () => Promise<unknown>) => {
    try {
      await change();
      await load();
    } catch (err) {
      Alert.alert(failure, errorText(err, 'Try again.'));
    }
  };

  const runTest = async (model: AIModel) => {
    setTesting(model.id);
    try {
      const result = await llmApi.testModel(model.id);
      setResults((current) => ({ ...current, [model.id]: result }));
      await load();
    } catch (err) {
      setResults((current) => ({
        ...current,
        [model.id]: { ok: false, error: errorText(err, 'Test failed'), latencyMs: 0 }
      }));
    } finally {
      setTesting(null);
    }
  };

  /** The last failure of a model: this visit's test, else what the pipeline met. */
  const errorOf = (model: AIModel) => {
    const result = results[model.id];
    return result && !result.ok ? result.error : model.lastError;
  };

  return { providers, models, loading, testing, load, act, runTest, errorOf };
}

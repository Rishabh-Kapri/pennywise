import { useState } from 'react';
import { attempt, errorMessage } from '@/utils';
import { deleteAIModel, reorderAIModels, setAIModelEnabled, setDefaultAIModel, testAIModel } from '../api';
import { EMBEDDING_SWITCH_WARNING } from '../modelKinds';
import type { AIModel, AIModelTestResult } from '../types';

/** What can be done to a saved model, and how its last test here went. `reload` runs after each change. */
export function useModelActions(reload: () => Promise<void>) {
  const [testing, setTesting] = useState<string | null>(null);
  const [results, setResults] = useState<Record<string, AIModelTestResult>>({});

  const test = async (model: AIModel) => {
    const keepResult = (result: AIModelTestResult) => setResults((current) => ({ ...current, [model.id]: result }));
    setTesting(model.id);
    try {
      keepResult(await testAIModel(model.id));
      await reload();
    } catch (err) {
      keepResult({ ok: false, error: errorMessage(err, 'Test failed'), latencyMs: 0 });
    } finally {
      setTesting(null);
    }
  };

  const change = (failed: string, save: () => Promise<unknown>) =>
    attempt(failed, async () => {
      await save();
      await reload();
    });

  return {
    testing,
    results,
    test,
    makeDefault: async (model: AIModel) => {
      if (model.kind === 'embedding' && !window.confirm(EMBEDDING_SWITCH_WARNING)) return;
      await change('Could not change the default', () => setDefaultAIModel(model.id));
    },
    toggle: (model: AIModel) =>
      change(`Could not ${model.enabled ? 'disable' : 'enable'} the model`, () =>
        setAIModelEnabled(model.id, !model.enabled),
      ),
    /** Swaps a model with its neighbour. The default always stays first, so it can't be moved or passed. */
    move: (list: AIModel[], index: number, direction: -1 | 1) => {
      const ids = list.map((m) => m.id);
      [ids[index], ids[index + direction]] = [ids[index + direction], ids[index]];
      return change('Could not change the order', () => reorderAIModels(list[index].kind, ids));
    },
    remove: async (model: AIModel) => {
      if (!window.confirm(`Remove ${model.slug}? Pipeline steps that used it go back to your default.`)) return;
      await change('Could not remove the model', () => deleteAIModel(model.id));
    },
  };
}

export type ModelActions = ReturnType<typeof useModelActions>;

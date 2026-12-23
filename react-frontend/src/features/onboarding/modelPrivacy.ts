import type { AIModel, AIModelKind } from './types';

export type PrivacyTask = 'assistant' | 'messages' | 'categories' | 'statements' | 'receipts';
export type PrivacyMode = 'exact' | 'aggregates' | 'no_amounts' | 'off';

export interface PrivacyRule {
  mode: PrivacyMode;
  /** Send the notes on transactions. Assistant only. */
  notes?: boolean;
}

/** What a model may be sent, by task. A task that isn't listed uses its default (`privacyRule`). */
export type ModelPrivacy = Partial<Record<PrivacyTask, PrivacyRule>>;

export const PRIVACY_INTRO =
  'Account numbers, phone numbers, email and UPI addresses, passwords and tokens are always hidden from every model.';

export const PRIVACY_MODES: Record<PrivacyMode, string> = {
  exact: 'Exact amounts',
  aggregates: 'Totals only',
  no_amounts: 'No amounts',
  off: "Don't use",
};

export const PRIVACY_TASKS: { task: PrivacyTask; label: string; hint: string; modes: PrivacyMode[] }[] = [
  {
    task: 'assistant',
    label: 'Assistant',
    hint: 'Your chats, their titles and what it remembers.',
    modes: ['exact', 'aggregates', 'no_amounts', 'off'],
  },
  {
    task: 'messages',
    label: 'Reading messages',
    hint: 'Finding the payment in a bank email or text. It needs the amount.',
    modes: ['exact', 'off'],
  },
  {
    task: 'categories',
    label: 'Choosing categories',
    hint: 'Picking the payee and category.',
    modes: ['exact', 'no_amounts', 'off'],
  },
  {
    task: 'statements',
    label: 'Reading statements',
    hint: 'Turning a statement into rows. It needs the amounts.',
    modes: ['exact', 'off'],
  },
  {
    task: 'receipts',
    label: 'Reading receipts',
    hint: "Sends the picture, so names and numbers on it can't be hidden. Off unless the model runs on your own server.",
    modes: ['exact', 'off'],
  },
];

/** Decision models only sort messages. Embedding models have nothing to choose. */
export const privacyTasks = (kind: AIModelKind) =>
  PRIVACY_TASKS.filter(({ task }) => kind === 'chat' || (kind === 'decision' && task === 'messages'));

type RunsOn = Pick<AIModel, 'provider' | 'slug'>;

/** Receipts stay on the user's own server unless they allow another model. Mirrors `UserLLMModel.PrivacyRule`. */
const defaultMode = (model: RunsOn, task: PrivacyTask): PrivacyMode =>
  task === 'receipts' && (model.provider !== 'ollama' || model.slug.endsWith('cloud')) ? 'off' : 'exact';

export const privacyRule = (model: RunsOn, privacy: ModelPrivacy | undefined, task: PrivacyTask): PrivacyRule =>
  privacy?.[task] ?? { mode: defaultMode(model, task) };

/** Only what differs from the default, e.g. "Assistant: totals only". */
export const describePrivacy = (model: AIModel) =>
  privacyTasks(model.kind)
    .flatMap(({ task, label }) => {
      const rule = privacyRule(model, model.privacy, task);
      const parts = [
        ...(rule.mode === defaultMode(model, task) ? [] : [PRIVACY_MODES[rule.mode].toLowerCase()]),
        ...(rule.notes ? ['with notes'] : []),
      ];
      return parts.length ? [`${label}: ${parts.join(', ')}`] : [];
    })
    .join(' · ');

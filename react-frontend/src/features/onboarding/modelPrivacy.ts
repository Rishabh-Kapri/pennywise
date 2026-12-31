import type { AIModel, AIModelKind } from './types';

export type PrivacyTask = 'assistant' | 'messages' | 'categories' | 'statements' | 'receipts';
export type PrivacyMode = 'exact' | 'redacted' | 'aggregates' | 'no_amounts' | 'off';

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
  redacted: 'Redacted',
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
    hint: 'Finding the payment in a bank email or text. Redacted sends the amount and date, with names, places and other numbers left blank.',
    modes: ['exact', 'redacted', 'off'],
  },
  {
    task: 'categories',
    label: 'Choosing categories',
    hint: 'Picking the payee and category. Redacted sends the shop, the amount and your category names. A payee who may be a person goes to Review instead.',
    modes: ['exact', 'redacted', 'no_amounts', 'off'],
  },
  {
    task: 'statements',
    label: 'Reading statements',
    hint: 'Turning a statement into rows. Statements carry your name and address, so only a model on your own server reads them.',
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

export const inCloud = (model: RunsOn) => model.provider !== 'ollama' || model.slug.endsWith('cloud');

const isRedactable = (task: PrivacyTask) => task === 'messages' || task === 'categories';

/**
 * What the user can pick for a task. A cloud model reads no statements, and gets
 * messages redacted at most. Mirrors `UserLLMModel.PrivacyRule`.
 */
export const privacyModes = (model: RunsOn, task: PrivacyTask): PrivacyMode[] => {
  const { modes } = PRIVACY_TASKS.find((t) => t.task === task)!;
  if (!inCloud(model)) return modes;
  if (task === 'statements') return ['off'];
  return isRedactable(task) ? modes.filter((mode) => mode !== 'exact') : modes;
};

/** A cloud model's text is redacted whether or not it gets the amounts. */
export const privacyModeLabel = (model: RunsOn, task: PrivacyTask, mode: PrivacyMode) =>
  mode === 'no_amounts' && isRedactable(task) && inCloud(model) ? 'Redacted, no amounts' : PRIVACY_MODES[mode];

/** Receipts stay on the user's own server unless they allow another model. */
const defaultMode = (model: RunsOn, task: PrivacyTask): PrivacyMode =>
  task === 'receipts' && inCloud(model) ? 'off' : privacyModes(model, task)[0];

export const privacyRule = (model: RunsOn, privacy: ModelPrivacy | undefined, task: PrivacyTask): PrivacyRule => {
  const saved = privacy?.[task];
  if (saved && privacyModes(model, task).includes(saved.mode)) return saved;
  // Notes go to a model on the user's own server unless they say otherwise.
  return { mode: defaultMode(model, task), ...(task === 'assistant' && !inCloud(model) ? { notes: true } : {}) };
};

/** Only what differs from the default, e.g. "Assistant: totals only". */
export const describePrivacy = (model: RunsOn & Pick<AIModel, 'kind' | 'privacy'>) =>
  privacyTasks(model.kind)
    .flatMap(({ task, label }) => {
      const rule = privacyRule(model, model.privacy, task);
      const parts = [
        ...(rule.mode === defaultMode(model, task) ? [] : [privacyModeLabel(model, task, rule.mode).toLowerCase()]),
        ...(rule.notes && inCloud(model) ? ['with notes'] : []),
      ];
      return parts.length ? [`${label}: ${parts.join(', ')}`] : [];
    })
    .join(' · ');

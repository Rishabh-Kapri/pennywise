import type { AIModel, AIModelKind } from './types';

export type PrivacyTask = 'assistant' | 'messages' | 'categories' | 'statements';
export type PrivacyMode = 'exact' | 'aggregates' | 'no_amounts' | 'off';

export interface PrivacyRule {
  mode: PrivacyMode;
  /** Send the notes on transactions. Assistant only. */
  notes?: boolean;
}

/** What a model may be sent, by task. A task that isn't listed sends exact amounts. */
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
];

/** Decision models only sort messages. Embedding models have nothing to choose. */
export const privacyTasks = (kind: AIModelKind) =>
  PRIVACY_TASKS.filter(({ task }) => kind === 'chat' || (kind === 'decision' && task === 'messages'));

export const privacyRule = (privacy: ModelPrivacy | undefined, task: PrivacyTask): PrivacyRule =>
  privacy?.[task] ?? { mode: 'exact' };

/** Only what differs from the default, e.g. "Assistant: totals only". */
export const describePrivacy = (model: AIModel) =>
  privacyTasks(model.kind)
    .flatMap(({ task, label }) => {
      const rule = privacyRule(model.privacy, task);
      const parts = [
        ...(rule.mode === 'exact' ? [] : [PRIVACY_MODES[rule.mode].toLowerCase()]),
        ...(rule.notes ? ['with notes'] : []),
      ];
      return parts.length ? [`${label}: ${parts.join(', ')}`] : [];
    })
    .join(' · ');

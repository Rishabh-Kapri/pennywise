import type { AgentModelOption } from '../types/agent.types';

export const AGENT_MODEL_OPTIONS: AgentModelOption[] = [
  {
    key: 'sonnet-4-6',
    label: 'Claude Sonnet 4.6',
    shortLabel: 'Sonnet 4.6',
    provider: 'anthropic',
    modelName: 'claude-sonnet-4-6',
  },
  {
    key: 'gpt-5.4',
    label: 'GPT 5.4',
    shortLabel: 'GPT 5.4',
    provider: 'openai',
    modelName: 'gpt-5.4',
  },
  {
    key: 'gpt-5.4-mini',
    label: 'GPT 5.4 Mini',
    shortLabel: 'GPT Mini',
    provider: 'openai',
    modelName: 'gpt-5.4-mini',
  },
  {
    key: 'openrouter-haiku-4-5',
    label: 'OpenRouter Claude Haiku 4.5',
    shortLabel: 'OR Haiku 4.5',
    provider: 'openrouter',
    modelName: 'anthropic/claude-haiku-4.5',
  },
  {
    key: 'openrouter-sonnet-4-5',
    label: 'OpenRouter Claude Sonnet 4.5',
    shortLabel: 'OR Sonnet 4.5',
    provider: 'openrouter',
    modelName: 'anthropic/claude-sonnet-4.5',
  },
  {
    key: 'haiku-4-5',
    label: 'Claude Haiku 4.5',
    shortLabel: 'Haiku 4.5',
    provider: 'anthropic',
    modelName: 'claude-haiku-4-5',
  },
  {
    key: 'lumo',
    label: 'Lumo Max',
    shortLabel: 'Lumo Max',
    provider: 'lumo',
    modelName: 'lumo-max',
  },
];

export const DEFAULT_AGENT_MODEL_KEY = 'sonnet-4-6';

import { apiClient } from '@/utils';

export type AgentPrivacy = 'redacted' | 'totals' | 'exact';

export interface AgentConnection {
  id: string;
  name: string;
  keyHint: string;
  access: 'read';
  privacy: AgentPrivacy;
  createdAt: string;
  lastUsedAt?: string;
}

export const AGENT_PRIVACY: { value: AgentPrivacy; label: string; hint: string }[] = [
  {
    value: 'redacted',
    label: 'Redacted',
    hint: 'Shops stay readable. People, accounts and anything unclear become names like "Payee 3f9a2c". Amounts and dates are real.',
  },
  {
    value: 'totals',
    label: 'Totals only',
    hint: 'Monthly totals by category and the budget. No single transactions, payees or account balances.',
  },
  {
    value: 'exact',
    label: 'Exact',
    hint: 'Real names of people, accounts and categories. Account and phone numbers in them stay hidden.',
  },
];

export const agentsApi = {
  list: () => apiClient.get<AgentConnection[]>('agent-connections'),
  create: (body: { name: string; privacy: AgentPrivacy }) =>
    apiClient.post<{ connection: AgentConnection; key: string }, typeof body>('agent-connections', body),
  update: (id: string, body: { name: string; privacy: AgentPrivacy }) =>
    apiClient.put<AgentConnection, typeof body>(`agent-connections/${id}`, body),
  disconnect: (id: string) => apiClient.delete<void>(`agent-connections/${id}`),
};

export interface ConnectCommand {
  agent: string;
  command: string;
  note?: string;
}

/** What to run in a terminal to connect each agent. */
export function connectCommands(url: string, key: string): ConnectCommand[] {
  return [
    {
      agent: 'Claude Code',
      command: `claude mcp add --transport http --scope user pennywise ${url} --header "Authorization: Bearer ${key}"`,
    },
    {
      agent: 'Codex',
      command: `export PENNYWISE_AGENT_KEY=${key}\ncodex mcp add pennywise --url ${url} --bearer-token-env-var PENNYWISE_AGENT_KEY`,
      note: 'Codex reads the key each time it starts, so also add the export line to your shell profile.',
    },
  ];
}

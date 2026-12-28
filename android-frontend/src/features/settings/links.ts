import {
  BadgeCheck,
  Bot,
  Brain,
  FileCheck2,
  Files,
  HandCoins,
  Landmark,
  ListChecks,
  Mail,
  Plug,
  Receipt,
  Repeat,
  Store,
  Tags,
  WalletCards,
  Workflow,
  type LucideIcon
} from 'lucide-react-native';

interface SettingsLink {
  Icon: LucideIcon;
  label: string;
  description: string;
  screen:
    | 'Accounts'
    | 'Payees'
    | 'Documents'
    | 'Reconcile'
    | 'Tags'
    | 'Loans'
    | 'Recurring'
    | 'Bills'
    | 'MoneyOwed'
    | 'Jobs'
    | 'Pipelines'
    | 'AI'
    | 'PredictionReview'
    | 'Learned'
    | 'ConnectedAgents'
    | 'Mail';
}

export const LIBRARY: SettingsLink[] = [
  { Icon: WalletCards, label: 'Accounts', description: 'Cards and bank accounts: balances, statements, add or edit', screen: 'Accounts' },
  { Icon: Store, label: 'Payees', description: 'Merge payees, see spending per payee, edit rules', screen: 'Payees' },
  { Icon: Files, label: 'Documents', description: 'Every receipt and scan in this budget', screen: 'Documents' },
  { Icon: FileCheck2, label: 'Statements', description: 'Upload bank and card statements and reconcile them', screen: 'Reconcile' },
  { Icon: Tags, label: 'Tags', description: 'Create, rename, and recolor transaction tags', screen: 'Tags' },
  { Icon: Landmark, label: 'Loans', description: 'Payoff progress, interest split, payoff simulator', screen: 'Loans' },
  { Icon: Repeat, label: 'Recurring', description: 'Rent, salary, subscriptions: created when due', screen: 'Recurring' },
  { Icon: Receipt, label: 'Upcoming bills', description: 'From your email and payments you track', screen: 'Bills' },
  { Icon: HandCoins, label: 'Money owed to me', description: 'Refunds, reimbursements and money you lent', screen: 'MoneyOwed' }
];

export const AUTOMATION: SettingsLink[] = [
  { Icon: ListChecks, label: 'Jobs', description: 'What happened to each message, step by step', screen: 'Jobs' },
  { Icon: Workflow, label: 'Pipelines', description: 'Which adapter and model each step uses', screen: 'Pipelines' },
  { Icon: Bot, label: 'AI & Predictions', description: 'AI keys and models, classifier performance, API keys', screen: 'AI' },
  { Icon: BadgeCheck, label: 'Prediction Review', description: 'Confirm or correct what the AI classified', screen: 'PredictionReview' },
  {
    Icon: Brain,
    label: 'What Pennywise learned',
    description: 'Where payments and things you buy go. Correct it or forget it',
    screen: 'Learned'
  },
  { Icon: Mail, label: 'Email sync', description: 'Gmail accounts that bank alerts are read from', screen: 'Mail' },
  { Icon: Plug, label: 'Connected agents', description: 'Let Claude Code, Codex and others read this budget', screen: 'ConnectedAgents' }
];

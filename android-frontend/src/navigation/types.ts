import type { NativeStackNavigationProp } from '@react-navigation/native-stack';
import type { PlanTab } from '../features/planning/PlanScreen';
import type { NavigatorScreenParams } from '@react-navigation/native';

export type AuthStackParamList = {
  Login: undefined;
};

export type AppTabParamList = {
  Dashboard: undefined;
  Budget: undefined;
  Transactions:
    | {
        accountId?: string;
        categoryId?: string;
        categoryName?: string;
        payeeId?: string;
        payeeName?: string;
        month?: string;
        /** a home-screen widget asked for the bill scanner or a new transaction */
        open?: 'scan' | 'add';
      }
    | undefined;
  Reports: undefined;
};

export type RootStackParamList = {
  Main: NavigatorScreenParams<AppTabParamList>;
  Settings: undefined;
  Documents: undefined;
  /** with an accountId: that card's statements only, uploads go to it */
  Reconcile: { accountId?: string } | undefined;
  Accounts: undefined;
  Account: { id: string };
  Statement: { id: string };
  Tags: undefined;
  /** opens on Review unless told otherwise */
  Jobs: { view?: 'review' | 'activity' | 'schedules' } | undefined;
  Pipelines: undefined;
  AI: undefined;
  Loans: undefined;
  Payees: undefined;
  Sharing: undefined;
  Recurring: undefined;
  Bills: undefined;
  Alerts: undefined;
  Plan: { tab?: PlanTab } | undefined;
  MoneyOwed: undefined;
  PredictionReview: undefined;
  Mail: undefined;
  ConnectedAgents: undefined;
  Learned: undefined;
  SmsImport: undefined;
  Penny: undefined;
  /** a budget category, for the budget's selected month */
  Category: { id: string };
};

export type RootNavigation = NativeStackNavigationProp<RootStackParamList>;

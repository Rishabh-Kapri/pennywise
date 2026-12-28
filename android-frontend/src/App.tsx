import 'react-native-gesture-handler';
import { useCallback, useEffect, useState } from 'react';
import { Provider } from 'react-redux';
import { createNavigationContainerRef, DarkTheme, DefaultTheme, NavigationContainer } from '@react-navigation/native';
import { createBottomTabNavigator } from '@react-navigation/bottom-tabs';
import { createNativeStackNavigator } from '@react-navigation/native-stack';
import { SafeAreaProvider } from 'react-native-safe-area-context';
import { StatusBar } from 'expo-status-bar';
import { ChartPie, House, ReceiptText, Wallet } from 'lucide-react-native';
import { useAppDispatch, useAppSelector } from './app/hooks';
import { store } from './app/store';
import { LoadingStateView } from './components/LoadingStateView';
import { colors, scheme } from './theme';
import { FloatingTabBar } from './components/FloatingTabBar';
import { useAutoUpdate } from './utils/autoUpdate';
import { useReloadOnSchemeChange } from './utils/schemeReload';
import { apiClient } from './utils/api';
import type { AppTabParamList, AuthStackParamList, RootStackParamList } from './navigation/types';
import { hydrateAuth } from './features/auth/store/authSlice';
import { LoginScreen } from './features/auth/screens/LoginScreen';
import { fetchAllBudgets } from './features/budget/store/budgetSlice';
import { BudgetOnboardingScreen } from './features/budget/screens/BudgetOnboardingScreen';
import { DashboardScreen } from './features/dashboard/screens/DashboardScreen';
import { BudgetScreen } from './features/budget/screens/BudgetScreen';
import { CategoryScreen } from './features/category/screens/CategoryScreen';
import { TransactionsScreen } from './features/transactions/screens/TransactionsScreen';
import { PayeesScreen } from './features/payees/screens/PayeesScreen';
import { LoansScreen } from './features/loans/screens/LoansScreen';
import { AccountScreen } from './features/accounts/screens/AccountScreen';
import { AccountsScreen } from './features/accounts/screens/AccountsScreen';
import { ReportsScreen } from './features/reports/screens/ReportsScreen';
import { SettingsScreen } from './features/settings/screens/SettingsScreen';
import { DocumentsScreen } from './features/documents/screens/DocumentsScreen';
import { BootSplash, holdNativeSplash } from './components/BootSplash';
import { ReconcileScreen } from './features/reconcile/screens/ReconcileScreen';
import { StatementScreen } from './features/reconcile/screens/StatementScreen';
import { TagsScreen } from './features/tags/screens/TagsScreen';
import { JobsScreen } from './features/jobs/screens/JobsScreen';
import { PipelinesScreen } from './features/jobs/screens/PipelinesScreen';
import { AIScreen } from './features/ai/screens/AIScreen';
import { SharingScreen } from './features/sharing/screens/SharingScreen';
import { BillsScreen } from './features/bills/BillsScreen';
import { MoneyOwedScreen } from './features/owed/MoneyOwedScreen';
import { RecurringScreen } from './features/recurring/screens/RecurringScreen';
import { PredictionReviewScreen } from './features/predictionReview/screens/PredictionReviewScreen';
import { ConnectedAgentsScreen } from './features/connectedAgents/ConnectedAgentsScreen';
import { LearnedScreen } from './features/memory/LearnedScreen';
import { PaymentQuestionSheet } from './features/memory/PaymentQuestionSheet';
import { MailScreen } from './features/mail/screens/MailScreen';
import { SmsImportScreen } from './features/sms/SmsImportScreen';
import { WebSocketProvider } from './features/websocket/WebSocketProvider';
import { AgentChat } from './features/agent/components/AgentChat';
import { AlertsScreen } from './features/alerts/AlertsScreen';
import { AlertTaps } from './features/alerts/AlertTaps';
import { WidgetTaps } from './features/widgets/WidgetTaps';
import { PlanScreen } from './features/planning/PlanScreen';
import { registerDevicePushToken } from './features/notifications/push';
import { setupLocationSnap } from './features/notifications/locationSnapTask';
import { flushSmsOutbox } from './features/sms/smsForwarder';


// defines the background notification task; must happen at module scope so the
// task exists when Android wakes the app headlessly
setupLocationSnap();

const AuthStack = createNativeStackNavigator<AuthStackParamList>();
const RootStack = createNativeStackNavigator<RootStackParamList>();
const Tab = createBottomTabNavigator<AppTabParamList>();

const navigationRef = createNavigationContainerRef<RootStackParamList>();
/** The root stack's top screen; undefined until there is one. */
const currentScreen = () => (navigationRef.isReady() ? navigationRef.getRootState()?.routes.at(-1)?.name : undefined);

const baseNavigationTheme = scheme === 'light' ? DefaultTheme : DarkTheme;
const navigationTheme = {
  ...baseNavigationTheme,
  colors: {
    ...baseNavigationTheme.colors,
    primary: colors.primary,
    background: colors.background,
    card: colors.surface,
    text: colors.text,
    border: colors.border,
    notification: colors.danger
  }
};

function AuthNavigator() {
  return (
    <AuthStack.Navigator screenOptions={{ headerShown: false }}>
      <AuthStack.Screen name="Login" getComponent={() => LoginScreen} />
    </AuthStack.Navigator>
  );
}

const TAB_ICON_SIZE = 20;

const TABS = {
  Dashboard: { label: 'Home', icon: (color: string) => <House color={color} size={TAB_ICON_SIZE} /> },
  Budget: { label: 'Budget', icon: (color: string) => <Wallet color={color} size={TAB_ICON_SIZE} /> },
  Transactions: { label: 'Transactions', icon: (color: string) => <ReceiptText color={color} size={TAB_ICON_SIZE} /> },
  Reports: { label: 'Reports', icon: (color: string) => <ChartPie color={color} size={TAB_ICON_SIZE} /> }
} satisfies Record<keyof AppTabParamList, unknown>;

// Screens are given through getComponent: with inline requires (metro.config.js)
// that leaves a screen's module unloaded until it is opened.
function AppTabs() {
  return (
    <Tab.Navigator
      initialRouteName="Dashboard"
      tabBar={(props) => <FloatingTabBar {...props} tabs={TABS} />}
      // a tab that isn't showing doesn't re-render on store changes; it catches up when opened
      screenOptions={{ headerShown: false, animation: 'fade', freezeOnBlur: true }}
    >
      <Tab.Screen name="Dashboard" getComponent={() => DashboardScreen} />
      <Tab.Screen name="Budget" getComponent={() => BudgetScreen} />
      <Tab.Screen name="Transactions" getComponent={() => TransactionsScreen} />
      <Tab.Screen name="Reports" getComponent={() => ReportsScreen} />
    </Tab.Navigator>
  );
}

function AppNavigator() {
  return (
    <>
      <WebSocketProvider />
      <RootStack.Navigator screenOptions={{ headerShown: false, animation: 'slide_from_right' }}>
        <RootStack.Screen name="Main" component={AppTabs} />
        <RootStack.Screen name="Settings" getComponent={() => SettingsScreen} />
        <RootStack.Screen name="Documents" getComponent={() => DocumentsScreen} />
        <RootStack.Screen name="Reconcile" getComponent={() => ReconcileScreen} />
        <RootStack.Screen name="Statement" getComponent={() => StatementScreen} />
        <RootStack.Screen name="Tags" getComponent={() => TagsScreen} />
        <RootStack.Screen name="Jobs" getComponent={() => JobsScreen} />
        <RootStack.Screen name="Pipelines" getComponent={() => PipelinesScreen} />
        <RootStack.Screen name="AI" getComponent={() => AIScreen} />
        <RootStack.Screen name="Loans" getComponent={() => LoansScreen} />
        <RootStack.Screen name="Accounts" getComponent={() => AccountsScreen} />
        <RootStack.Screen name="Account" getComponent={() => AccountScreen} />
        <RootStack.Screen name="Payees" getComponent={() => PayeesScreen} />
        <RootStack.Screen name="Sharing" getComponent={() => SharingScreen} />
        <RootStack.Screen name="Recurring" getComponent={() => RecurringScreen} />
        <RootStack.Screen name="Bills" getComponent={() => BillsScreen} />
        <RootStack.Screen name="Alerts" getComponent={() => AlertsScreen} />
        <RootStack.Screen name="Plan" getComponent={() => PlanScreen} />
        <RootStack.Screen name="MoneyOwed" getComponent={() => MoneyOwedScreen} />
        <RootStack.Screen name="PredictionReview" getComponent={() => PredictionReviewScreen} />
        <RootStack.Screen name="Mail" getComponent={() => MailScreen} />
        <RootStack.Screen name="ConnectedAgents" getComponent={() => ConnectedAgentsScreen} />
        <RootStack.Screen name="Learned" getComponent={() => LearnedScreen} />
        <RootStack.Screen name="SmsImport" getComponent={() => SmsImportScreen} />
        <RootStack.Screen name="Penny" getComponent={() => AgentChat} />
        <RootStack.Screen name="Category" getComponent={() => CategoryScreen} />
      </RootStack.Navigator>
      <PaymentQuestionSheet />
      <AlertTaps />
      <WidgetTaps />
    </>
  );
}

function RootContent() {
  const dispatch = useAppDispatch();
  const auth = useAppSelector((state) => state.auth);
  const budgets = useAppSelector((state) => state.budgets);
  const visit = useAppSelector((state) => state.scope.budget);

  useEffect(() => {
    dispatch(hydrateAuth());
  }, [dispatch]);

  useEffect(() => {
    if (auth.hydrated && auth.isAuthenticated) {
      dispatch(fetchAllBudgets());
      void registerDevicePushToken().catch((error) => console.log('[push] registration failed', error));
      void flushSmsOutbox();
    }
  }, [auth.hydrated, auth.isAuthenticated, dispatch]);

  if (!auth.hydrated) {
    return <LoadingStateView label="Restoring session" />;
  }

  if (!auth.isAuthenticated) {
    return <AuthNavigator />;
  }

  if (budgets.loading === 'pending' && !budgets.selectedBudget) {
    return <LoadingStateView label="Loading budget" />;
  }

  if (!budgets.selectedBudget) {
    return <BudgetOnboardingScreen />;
  }

  // Discard local pages, filters, navigation params and drafts with the budget.
  return <AppNavigator key={visit} />;
}

// Keep the native splash up until BootSplash has drawn its copy of the mark.
holdNativeSplash();

function AppShell() {
  const [splashDone, setSplashDone] = useState(false);
  // ready = RootContent is past its loading views
  const ready = useAppSelector(
    (state) =>
      state.auth.hydrated &&
      (!state.auth.isAuthenticated ||
        Boolean(state.budgets.selectedBudget) ||
        state.budgets.loading === 'success' ||
        state.budgets.loading === 'error')
  );
  const filled = useAppSelector((state) => Boolean(state.dashboard.cashFlow) && state.accounts.allAccounts.length > 0);
  const finishSplash = useCallback(() => setSplashDone(true), []);
  useReloadOnSchemeChange();
  useAutoUpdate(currentScreen);

  useEffect(() => {
    if (!__DEV__) return;
    apiClient
      .probeRoot()
      .then(({ status, body, url }) => {
        console.log(`[api-probe] GET ${url} -> ${status}: ${body}`);
      })
      .catch((error: unknown) => {
        console.log('[api-probe] GET /api failed', error);
      });
  }, []);

  return (
    <SafeAreaProvider>
      <StatusBar style={scheme === 'light' ? 'dark' : 'light'} />
      <NavigationContainer ref={navigationRef} theme={navigationTheme}>
        <RootContent />
      </NavigationContainer>
      {splashDone ? null : <BootSplash ready={ready} filled={filled} onDone={finishSplash} />}
    </SafeAreaProvider>
  );
}

export default function App() {
  return (
    <Provider store={store}>
      <AppShell />
    </Provider>
  );
}

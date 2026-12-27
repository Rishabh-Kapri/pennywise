import { useState, type ReactNode } from 'react';
import { Image, Pressable, StyleSheet, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import type { NativeStackNavigationProp } from '@react-navigation/native-stack';
import { SmsSettings } from '../../sms/SmsSettings';
import {
  BadgeCheck,
  Bot,
  Brain,
  Check,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  FileCheck2,
  Files,
  HandCoins,
  Receipt,
  Landmark,
  ListChecks,
  LogOut,
  Mail,
  Plug,
  Repeat,
  Store,
  Tags,
  UserRound,
  Users,
  WalletCards,
  Workflow
} from 'lucide-react-native';
import Constants from 'expo-constants';
import type { RootStackParamList } from '../../../navigation/types';
import { useAppDispatch, useAppSelector } from '../../../app/hooks';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { Screen } from '../../../components/Screen';
import { AppText } from '../../../components/AppText';
import { IconTile } from '../../../components/IconTile';
import { logout } from '../../auth/store/authSlice';
import { selectAllBudgets, selectSelectedBudget, setSelectedBudget, updateBudgetSelection } from '../../budget/store/budgetSlice';
import { config } from '../../../config/env';
import { AppUpdates } from '../components/AppUpdates';
import { ConnectedProviders } from '../components/ConnectedProviders';
import { DeleteAccount } from '../components/DeleteAccount';
import { useCurrentUser } from '../hooks/useCurrentUser';
import { colors, spacing } from '../../../theme';

function NavRow({
  icon,
  label,
  description,
  onPress,
  divider
}: {
  icon: ReactNode;
  label: string;
  description: string;
  onPress: () => void;
  divider?: boolean;
}) {
  return (
    <Pressable
      onPress={onPress}
      accessibilityRole="button"
      android_ripple={{ color: colors.surfaceStrong }}
      style={({ pressed }) => [styles.navRow, divider && styles.rowDivider, pressed && styles.pressed]}
    >
      <IconTile size={38}>{icon}</IconTile>
      <View style={styles.navMain}>
        <AppText weight="medium">{label}</AppText>
        <AppText variant="caption" muted>{description}</AppText>
      </View>
      <ChevronRight size={18} color={colors.muted} />
    </Pressable>
  );
}

function StatCell({ label, value }: { label: string; value: number | string }) {
  return (
    <View style={styles.statCell}>
      <AppText variant="heading" tabular>{value}</AppText>
      <AppText variant="caption" muted>{label}</AppText>
    </View>
  );
}

export function SettingsScreen() {
  const dispatch = useAppDispatch();
  const navigation = useNavigation<NativeStackNavigationProp<RootStackParamList>>();
  const user = useAppSelector((state) => state.auth.user);
  const budgets = useAppSelector(selectAllBudgets);
  const selectedBudget = useAppSelector(selectSelectedBudget);
  const accountCount = useAppSelector((state) => state.accounts.allAccounts.length);
  const [dangerOpen, setDangerOpen] = useState(false);
  const payeeCount = useAppSelector((state) => state.payees.allPayees.length);
  const tagCount = useAppSelector((state) => state.tags.tags.length);
  const transactionTotal = useAppSelector((state) => state.transactions.total);
  const { user: currentUser } = useCurrentUser();

  const chooseBudget = (budgetId?: string) => {
    const budget = budgets.find((item) => item.id === budgetId);
    if (!budget) return;
    dispatch(setSelectedBudget(budget));
    dispatch(updateBudgetSelection({ budget, isSelected: true }));
  };

  return (
    <Screen style={styles.screen}>
      <View style={styles.headerRow}>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Go back"
          style={({ pressed }) => [styles.backButton, pressed && styles.pressed]}
          onPress={() => navigation.goBack()}
        >
          <ChevronLeft size={20} color={colors.text} />
        </Pressable>
        <AppText variant="title">Settings</AppText>
      </View>

      <Card style={styles.profileCard}>
        {user?.picture ? (
          <Image source={{ uri: user.picture }} style={styles.profilePhoto} />
        ) : (
          <IconTile size={52}>
            <UserRound color={colors.primary} size={24} />
          </IconTile>
        )}
        <View style={styles.profileMain}>
          <AppText variant="heading">{user?.name ?? 'Pennywise user'}</AppText>
          <AppText variant="caption" muted>{user?.email ?? 'Signed in'}</AppText>
          <AppText variant="caption" tone="faint">Signed in with Google</AppText>
        </View>
      </Card>

      <View style={styles.section}>
        <AppText variant="label" tone="faint" style={styles.sectionLabel}>At a glance</AppText>
        <Card style={styles.statsCard}>
          <StatCell label="Accounts" value={accountCount} />
          <View style={styles.statDivider} />
          <StatCell label="Payees" value={payeeCount} />
          <View style={styles.statDivider} />
          <StatCell label="Tags" value={tagCount} />
          <View style={styles.statDivider} />
          <StatCell label="Transactions" value={transactionTotal} />
        </Card>
      </View>

      {currentUser ? <ConnectedProviders providers={currentUser.providers ?? []} /> : null}

      <View style={styles.section}>
        <AppText variant="label" tone="faint" style={styles.sectionLabel}>Library</AppText>
        <Card style={styles.listCard}>
          <NavRow
            icon={<WalletCards color={colors.primary} size={18} />}
            label="Accounts"
            description="Cards and bank accounts: balances, statements, add or edit"
            onPress={() => navigation.navigate('Accounts')}
          />
          <NavRow
            icon={<Store color={colors.primary} size={18} />}
            label="Payees"
            description="Merge payees, see spending per payee, edit rules"
            onPress={() => navigation.navigate('Payees')}
            divider
          />
          <NavRow
            icon={<Files color={colors.primary} size={18} />}
            label="Documents"
            description="Every receipt and scan in this budget"
            onPress={() => navigation.navigate('Documents')}
            divider
          />
          <NavRow
            icon={<FileCheck2 color={colors.primary} size={18} />}
            label="Statements"
            description="Upload bank and card statements and reconcile them"
            onPress={() => navigation.navigate('Reconcile')}
            divider
          />
          <NavRow
            icon={<Tags color={colors.primary} size={18} />}
            label="Tags"
            description="Create, rename, and recolor transaction tags"
            onPress={() => navigation.navigate('Tags')}
            divider
          />
          <NavRow
            icon={<Landmark color={colors.primary} size={18} />}
            label="Loans"
            description="Payoff progress, interest split, payoff simulator"
            onPress={() => navigation.navigate('Loans')}
            divider
          />
          <NavRow
            icon={<Repeat color={colors.primary} size={18} />}
            label="Recurring"
            description="Rent, salary, subscriptions: created when due"
            onPress={() => navigation.navigate('Recurring')}
            divider
          />
          <NavRow
            icon={<Receipt color={colors.primary} size={18} />}
            label="Upcoming bills"
            description="From your email and payments you track"
            onPress={() => navigation.navigate('Bills')}
            divider
          />
          <NavRow
            icon={<HandCoins color={colors.primary} size={18} />}
            label="Money owed to me"
            description="Refunds, reimbursements and money you lent"
            onPress={() => navigation.navigate('MoneyOwed')}
            divider
          />
        </Card>
      </View>

      <View style={styles.section}>
        <AppText variant="label" tone="faint" style={styles.sectionLabel}>Automation</AppText>
        <Card style={styles.listCard}>
          <NavRow
            icon={<ListChecks color={colors.primary} size={18} />}
            label="Jobs"
            description="What happened to each message, step by step"
            onPress={() => navigation.navigate('Jobs')}
            divider
          />
          <NavRow
            icon={<Workflow color={colors.primary} size={18} />}
            label="Pipelines"
            description="Which adapter and model each step uses"
            onPress={() => navigation.navigate('Pipelines')}
            divider
          />
          <NavRow
            icon={<Bot color={colors.primary} size={18} />}
            label="AI & Predictions"
            description="AI keys and models, classifier performance, API keys"
            onPress={() => navigation.navigate('AI')}
            divider
          />
          <NavRow
            icon={<BadgeCheck color={colors.primary} size={18} />}
            label="Prediction Review"
            description="Confirm or correct what the AI classified"
            onPress={() => navigation.navigate('PredictionReview')}
            divider
          />
          <NavRow
            icon={<Brain color={colors.primary} size={18} />}
            label="What Pennywise learned"
            description="Where payments and things you buy go. Correct it or forget it"
            onPress={() => navigation.navigate('Learned')}
            divider
          />
          <NavRow
            icon={<Mail color={colors.primary} size={18} />}
            label="Email sync"
            description="Gmail accounts that bank alerts are read from"
            onPress={() => navigation.navigate('Mail')}
            divider
          />
          <NavRow
            icon={<Plug color={colors.primary} size={18} />}
            label="Connected agents"
            description="Let Claude Code, Codex and others read this budget"
            onPress={() => navigation.navigate('ConnectedAgents')}
            divider
          />
        </Card>
      </View>

      {selectedBudget?.id && user?.id && (
        <SmsSettings key={user.id + selectedBudget.id} userId={user.id} budget={{ ...selectedBudget, id: selectedBudget.id }} />
      )}

      <View style={styles.section}>
        <AppText variant="label" tone="faint" style={styles.sectionLabel}>Budgets</AppText>
        <Card style={styles.listCard}>
          {budgets.map((budget, index) => {
            const selected = budget.id === selectedBudget?.id;
            return (
              <Pressable
                key={budget.id ?? budget.name}
                onPress={() => chooseBudget(budget.id)}
                android_ripple={{ color: colors.surfaceStrong }}
                style={({ pressed }) => [styles.budgetRow, index > 0 && styles.rowDivider, pressed && styles.pressed]}
              >
                <View style={styles.budgetMain}>
                  <AppText weight="medium">{budget.name}</AppText>
                  <AppText variant="caption" muted>{selected ? 'Selected budget' : 'Tap to switch'}</AppText>
                </View>
                {selected ? (
                  <View style={styles.selectedBadge}>
                    <Check size={13} color={colors.primary} />
                  </View>
                ) : null}
              </Pressable>
            );
          })}
        </Card>
        <Card style={styles.listCard}>
          <NavRow
            icon={<Users color={colors.primary} size={18} />}
            label="Sharing"
            description={`Who else can open ${selectedBudget?.name ?? 'this budget'}, and invites to you`}
            onPress={() => navigation.navigate('Sharing')}
          />
        </Card>
      </View>

      <View style={styles.section}>
        <AppText variant="label" tone="faint" style={styles.sectionLabel}>App</AppText>
        <Card style={styles.listCard}>
          <View style={styles.infoRow}>
            <AppText variant="caption" muted>Version</AppText>
            <AppText variant="caption" weight="medium" tabular>{Constants.expoConfig?.version ?? '—'}</AppText>
          </View>
          <View style={[styles.infoRow, styles.rowDivider]}>
            <AppText variant="caption" muted>API</AppText>
            <AppText variant="caption" weight="medium" numberOfLines={1} style={styles.infoValue}>
              {config.apiBaseUrl}
            </AppText>
          </View>
          <View style={[styles.infoRow, styles.rowDivider]}>
            <AppText variant="caption" muted>Budget ID</AppText>
            <AppText variant="caption" weight="medium" numberOfLines={1} style={styles.infoValue}>
              {selectedBudget?.id ?? '—'}
            </AppText>
          </View>
          <AppUpdates />
        </Card>
      </View>

      <View style={styles.section}>
        <Pressable
          accessibilityRole="button"
          accessibilityState={{ expanded: dangerOpen }}
          hitSlop={8}
          style={styles.dangerToggle}
          onPress={() => setDangerOpen((open) => !open)}
        >
          <AppText variant="label" tone="faint" style={styles.dangerLabel}>Danger zone</AppText>
          {dangerOpen ? <ChevronDown size={16} color={colors.faint} /> : <ChevronRight size={16} color={colors.faint} />}
        </Pressable>
        {dangerOpen ? <DeleteAccount /> : null}
      </View>

      <Button variant="danger" onPress={() => void dispatch(logout())}>
        <View style={styles.logoutContent}>
          <LogOut size={17} color={colors.danger} />
          <AppText weight="semibold" tone="danger">Log out</AppText>
        </View>
      </Button>
    </Screen>
  );
}

const styles = StyleSheet.create({
  screen: {
    gap: spacing.xl
  },
  headerRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md
  },
  backButton: {
    width: 38,
    height: 38,
    borderRadius: 19,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.surfaceStrong
  },
  profileCard: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.lg
  },
  profilePhoto: {
    width: 52,
    height: 52,
    borderRadius: 26
  },
  profileMain: {
    flex: 1,
    gap: 2
  },
  section: {
    gap: spacing.sm
  },
  sectionLabel: {
    marginLeft: spacing.xs
  },
  dangerToggle: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.xs,
    marginLeft: spacing.xs
  },
  dangerLabel: {
    flex: 1
  },
  statsCard: {
    flexDirection: 'row',
    alignItems: 'stretch',
    paddingVertical: spacing.md
  },
  statCell: {
    flex: 1,
    alignItems: 'center',
    gap: 2
  },
  statDivider: {
    width: StyleSheet.hairlineWidth,
    backgroundColor: colors.border
  },
  listCard: {
    paddingVertical: spacing.xs
  },
  budgetRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.md,
    paddingVertical: spacing.md
  },
  navRow: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.md,
    paddingVertical: spacing.md
  },
  navMain: {
    flex: 1,
    gap: 1
  },
  infoRow: {
    flexDirection: 'row',
    alignItems: 'center',
    justifyContent: 'space-between',
    gap: spacing.lg,
    paddingVertical: spacing.md
  },
  infoValue: {
    flexShrink: 1,
    textAlign: 'right'
  },
  rowDivider: {
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: colors.border
  },
  budgetMain: {
    flex: 1,
    gap: 1
  },
  selectedBadge: {
    width: 26,
    height: 26,
    borderRadius: 13,
    alignItems: 'center',
    justifyContent: 'center',
    backgroundColor: colors.primaryMuted
  },
  pressed: {
    opacity: 0.7
  },
  logoutContent: {
    flexDirection: 'row',
    gap: spacing.sm,
    alignItems: 'center'
  }
});

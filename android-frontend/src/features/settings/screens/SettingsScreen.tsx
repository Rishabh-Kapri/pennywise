import type { ReactNode } from 'react';
import { Pressable, StyleSheet, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { SmsSettings } from '../../sms/SmsSettings';
import { ChevronLeft, LogOut, Users } from 'lucide-react-native';
import Constants from 'expo-constants';
import type { RootNavigation } from '../../../navigation/types';
import { useAppDispatch, useAppSelector } from '../../../app/hooks';
import { layout } from '../../../components/layout';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { Screen } from '../../../components/Screen';
import { AppText, Caption } from '../../../components/AppText';
import { logout } from '../../auth/store/authSlice';
import { selectSelectedBudget } from '../../budget/store/budgetSlice';
import { config } from '../../../config/env';
import { AppUpdates } from '../components/AppUpdates';
import { ConnectedProviders } from '../components/ConnectedProviders';
import { useCurrentUser } from '../hooks/useCurrentUser';
import { colors, spacing } from '../../../theme';
import { ProfileCard } from '../components/ProfileCard';
import { GlanceCard } from '../components/GlanceCard';
import { AUTOMATION, LIBRARY } from '../links';
import { NavRow } from '../components/NavRow';
import { BudgetPicker } from '../components/BudgetPicker';
import { DangerZone } from '../components/DangerZone';

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <View style={layout.gapSm}>
      <AppText variant="label" tone="faint" style={styles.sectionLabel}>{title}</AppText>
      {children}
    </View>
  );
}

export function SettingsScreen() {
  const dispatch = useAppDispatch();
  const navigation = useNavigation<RootNavigation>();
  const user = useAppSelector((state) => state.auth.user);
  const selectedBudget = useAppSelector(selectSelectedBudget);
  const { user: currentUser } = useCurrentUser();

  return (
    <Screen style={layout.gapXl}>
      <View style={layout.rowMd}>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Go back"
          style={({ pressed }) => [layout.iconButton, pressed && layout.pressed]}
          onPress={() => navigation.goBack()}
        >
          <ChevronLeft size={20} color={colors.text} />
        </Pressable>
        <AppText variant="title">Settings</AppText>
      </View>

      <ProfileCard />

      <Section title="At a glance">
        <GlanceCard />
      </Section>

      {currentUser ? <ConnectedProviders providers={currentUser.providers ?? []} /> : null}

      <Section title="Library">
        <Card style={layout.padYXs}>
          {LIBRARY.map(({ Icon, label, description, screen }, index) => (
            <NavRow
              key={screen}
              icon={<Icon color={colors.primary} size={18} />}
              label={label}
              description={description}
              onPress={() => navigation.navigate(screen)}
              divider={index > 0}
            />
          ))}
        </Card>
      </Section>

      <Section title="Automation">
        <Card style={layout.padYXs}>
          {AUTOMATION.map(({ Icon, label, description, screen }) => (
            <NavRow
              key={screen}
              icon={<Icon color={colors.primary} size={18} />}
              label={label}
              description={description}
              onPress={() => navigation.navigate(screen)}
              divider
            />
          ))}
        </Card>
      </Section>

      {selectedBudget?.id && user?.id && (
        <SmsSettings key={user.id + selectedBudget.id} userId={user.id} budget={{ ...selectedBudget, id: selectedBudget.id }} />
      )}

      <Section title="Budgets">
        <BudgetPicker />
        <Card style={layout.padYXs}>
          <NavRow
            icon={<Users color={colors.primary} size={18} />}
            label="Sharing"
            description={`Who else can open ${selectedBudget?.name ?? 'this budget'}, and invites to you`}
            onPress={() => navigation.navigate('Sharing')}
          />
        </Card>
      </Section>

      <Section title="App">
        <Card style={layout.padYXs}>
          <View style={styles.infoRow}>
            <Caption>Version</Caption>
            <AppText variant="caption" weight="medium" tabular>{Constants.expoConfig?.version ?? '—'}</AppText>
          </View>
          <View style={[styles.infoRow, layout.dividerTop]}>
            <Caption>API</Caption>
            <AppText variant="caption" weight="medium" numberOfLines={1} style={styles.infoValue}>
              {config.apiBaseUrl}
            </AppText>
          </View>
          <View style={[styles.infoRow, layout.dividerTop]}>
            <Caption>Budget ID</Caption>
            <AppText variant="caption" weight="medium" numberOfLines={1} style={styles.infoValue}>
              {selectedBudget?.id ?? '—'}
            </AppText>
          </View>
          <AppUpdates />
        </Card>
      </Section>

      <DangerZone />

      <Button variant="danger" onPress={() => void dispatch(logout())}>
        <View style={layout.rowSm}>
          <LogOut size={17} color={colors.danger} />
          <AppText weight="semibold" tone="danger">Log out</AppText>
        </View>
      </Button>
    </Screen>
  );
}

const styles = StyleSheet.create({
  sectionLabel: {
    marginLeft: spacing.xs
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
  }
});

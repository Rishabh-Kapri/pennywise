import { useEffect, useState } from 'react';
import { Pressable, RefreshControl } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { AlertCircle } from 'lucide-react-native';
import type { RootNavigation } from '../../../navigation/types';
import { layout } from '../../../components/layout';
import { AppText } from '../../../components/AppText';
import { Screen } from '../../../components/Screen';
import { colors } from '../../../theme';
import { MessagesToReview } from '../../jobs/components/MessagesToReview';
import { CardWalletRow } from '../../accounts/components/CardWallet';
import { RecentDocumentsCard } from '../../documents/components/RecentDocumentsCard';
import { useDashboardData } from '../useDashboardData';
import { useBalance } from '../useBalance';
import { DashboardHeader } from '../components/DashboardHeader';
import { BalanceHero } from '../components/BalanceHero';
import { ThisMonthCard } from '../components/ThisMonthCard';
import { SpendingBarsCard } from '../components/SpendingBarsCard';
import { CategoriesSection } from '../components/CategoriesSection';
import { RecentActivity } from '../components/RecentActivity';
import { BalanceTrendCard } from '../components/BalanceTrendCard';
import { LoansCard } from '../components/LoansCard';

export function DashboardScreen() {
  const navigation = useNavigation<RootNavigation>();
  const { error, refreshing, refresh } = useDashboardData();
  const balance = useBalance();
  // What's below the screen waits a frame, so the first one isn't held up by it.
  const [opened, setOpened] = useState(false);
  useEffect(() => {
    const frame = requestAnimationFrame(() => setOpened(true));
    return () => cancelAnimationFrame(frame);
  }, []);

  const goTransactions = () => navigation.navigate('Main', { screen: 'Transactions' });
  const goBudget = () => navigation.navigate('Main', { screen: 'Budget' });
  const goReports = () => navigation.navigate('Main', { screen: 'Reports' });
  // the category screen reads the budget's selected month, which is also the
  // month the dashboard's spending report ends on
  const goCategory = (categoryId: string) => navigation.navigate('Category', { id: categoryId });

  return (
    <Screen
      style={layout.gapMd}
      refreshControl={<RefreshControl refreshing={refreshing} onRefresh={refresh} tintColor={colors.primary} />}
    >
      <DashboardHeader />

      {error ? (
        <Pressable style={[layout.notice, layout.tintDanger]} onPress={refresh}>
          <AlertCircle size={16} color={colors.danger} />
          <AppText variant="caption" style={layout.grow}>
            Some numbers didn't load. Tap to retry.
          </AppText>
        </Pressable>
      ) : null}

      <MessagesToReview onPress={() => navigation.navigate('Jobs', { view: 'review' })} />
      <BalanceHero balance={balance} onReady={goBudget} />
      <CardWalletRow onOpen={(id) => navigation.navigate('Account', { id })} />
      <ThisMonthCard onReports={goReports} />
      {opened ? (
        <>
          <SpendingBarsCard />
          <CategoriesSection onBudget={goBudget} onUncategorized={goTransactions} onCategory={goCategory} />
          <RecentActivity onSeeAll={goTransactions} />
          <BalanceTrendCard balance={balance} />
          <LoansCard />
          <RecentDocumentsCard />
        </>
      ) : null}
    </Screen>
  );
}

import { useCallback, useEffect, useState } from 'react';
import { Pressable, RefreshControl, StyleSheet, View } from 'react-native';
import { useNavigation } from '@react-navigation/native';
import { ChevronLeft } from 'lucide-react-native';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { Card } from '../../../components/Card';
import { Screen } from '../../../components/Screen';
import { colors } from '../../../theme';
import { apiClient } from '../../../utils/api';
import type { CipherPrediction } from '../../transactions/types';
import { useAppSelector } from '../../../app/hooks';
import { isOwner } from '../../sharing/types';
import { AIModelsPanel } from '../components/AIModelsPanel';
import { AIUsageCard } from '../components/AIUsageCard';
import { APIKeys } from '../components/APIKeys';
import { ClassificationPipeline } from '../components/ClassificationPipeline';
import { PredictionHistory } from '../components/PredictionHistory';
import { PredictionOverview } from '../components/PredictionOverview';
import { errorText } from '../../../utils/errors';

export function AIScreen() {
  const navigation = useNavigation();
  const budget = useAppSelector((state) => state.budgets.selectedBudget);
  const owner = isOwner(budget?.role);
  const [predictions, setPredictions] = useState<CipherPrediction[]>([]);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      setPredictions((await apiClient.get<CipherPrediction[]>('predictions/cipher')) ?? []);
      setError(null);
    } catch (err: unknown) {
      setPredictions([]);
      setError(errorText(err, 'Failed to load prediction data'));
    }
  }, []);

  useEffect(() => {
    void load().finally(() => setLoading(false));
  }, [load]);

  const onRefresh = useCallback(async () => {
    setRefreshing(true);
    await load();
    setRefreshing(false);
  }, [load]);

  return (
    <Screen
      style={layout.gapXl}
      refreshControl={
        <RefreshControl refreshing={refreshing} onRefresh={() => void onRefresh()} tintColor={colors.primary} />
      }
    >
      <View style={layout.rowMd}>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Go back"
          style={({ pressed }) => [layout.iconButton, pressed && layout.pressed]}
          onPress={() => navigation.goBack()}
        >
          <ChevronLeft size={20} color={colors.text} />
        </Pressable>
        <View style={styles.headerMain}>
          <AppText variant="title">AI & Predictions</AppText>
          <Caption>How the classifier is performing, and the keys that reach this budget</Caption>
        </View>
      </View>

      {error ? (
        <Card style={layout.tintDanger}>
          <AppText variant="caption" tone="danger">{error}</AppText>
        </Card>
      ) : null}

      {owner ? (
        <>
          <AIModelsPanel />
          <AIUsageCard />
        </>
      ) : (
        // The API refuses AI settings to members: a shared budget runs on its owner's keys and models.
        <Card>
          <Caption>
            {budget?.name ?? 'This budget'} is shared with you. Its AI runs on the owner's keys and models, so only
            they can change them.
          </Caption>
        </Card>
      )}

      {loading ? (
        <Card>
          <Caption>Loading prediction data…</Caption>
        </Card>
      ) : (
        <>
          <PredictionOverview predictions={predictions} />
          <ClassificationPipeline predictions={predictions} />
          <PredictionHistory predictions={predictions} />
        </>
      )}

      <APIKeys />
    </Screen>
  );
}

const styles = StyleSheet.create({
  headerMain: {
    flex: 1,
    gap: 2
  }
});

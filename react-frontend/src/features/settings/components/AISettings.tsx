import { useEffect, useState } from 'react';
import { useAppSelector } from '@/app/hooks';
import { selectSelectedBudget } from '@/features/budget/store/budgetSlice';
import { isOwner } from '@/features/sharing/types';
import type { CipherPrediction } from '@/features/transactions/types/transaction.types';
import { apiClient } from '@/utils';
import { APIKeysCard } from './ai/APIKeysCard';
import { HistoryCard } from './ai/HistoryCard';
import { PerformanceCard } from './ai/PerformanceCard';
import { ProvidersCard } from './ai/ProvidersCard';
import { AIUsageCard } from './AIUsageCard';
import card from './Card.module.css';
import styles from './AISettings.module.css';

export function AISettings() {
  const budget = useAppSelector(selectSelectedBudget);
  const owner = isOwner(budget?.role);
  const [predictions, setPredictions] = useState<CipherPrediction[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    apiClient
      .get<CipherPrediction[]>('predictions/cipher')
      .then((data) => setPredictions(data ?? []))
      .catch(() => setPredictions([]))
      .finally(() => setLoading(false));
  }, []);

  return (
    <div className={styles.aiSection}>
      {owner ? (
        <>
          <ProvidersCard />
          <AIUsageCard />
        </>
      ) : (
        // The API refuses AI settings to members: a shared budget runs on
        // its owner's keys and models.
        <div className={card.card}>
          <p>
            {budget?.name ?? 'This budget'} is shared with you. Its AI runs on the owner's keys and models, so
            only they can change them here. Your own AI setup applies to budgets you own.
          </p>
        </div>
      )}
      {loading ? (
        <div className={`${card.card} ${styles.skeleton}`} aria-busy="true">
          Loading predictions…
        </div>
      ) : (
        <>
          <PerformanceCard predictions={predictions} />
          <HistoryCard predictions={predictions} />
        </>
      )}
      <APIKeysCard />
    </div>
  );
}

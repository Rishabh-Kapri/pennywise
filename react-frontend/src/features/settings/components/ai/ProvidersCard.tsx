import { useCallback, useState } from 'react';
import { CheckCircle, Sparkle, WarningCircle } from '@phosphor-icons/react';
import { useAppSelector } from '@/app/hooks';
import { selectIsDemoUser } from '@/features/auth/store/authSlice';
import { AIProvidersPanel } from '@/features/onboarding/components/AIProvidersPanel';
import type { AISetup } from '@/features/onboarding/hooks/useAISetup';
import { usableModels } from '@/features/onboarding/types';
import { SettingsCard } from './SettingsCard';
import { StatusPill } from './StatusPill';
import card from './SettingsCard.module.css';
import styles from './ProvidersCard.module.css';

export function ProvidersCard() {
  const isDemoUser = useAppSelector(selectIsDemoUser);
  const [setup, setSetup] = useState<AISetup | null>(null);
  const handleChange = useCallback((next: AISetup) => setSetup(next), []);
  const usable = setup ? usableModels(setup.providers, setup.models).length : 0;
  const hasChat = setup ? usableModels(setup.providers, setup.models, 'chat').length > 0 : false;

  const status =
    setup === null ? null : hasChat ? (
      <StatusPill tone="good">
        <CheckCircle size={14} weight="fill" aria-hidden="true" />
        {usable} {usable === 1 ? 'model' : 'models'}
      </StatusPill>
    ) : (
      <StatusPill tone="warning">
        <WarningCircle size={14} weight="fill" aria-hidden="true" />
        Not set up
      </StatusPill>
    );

  return (
    <SettingsCard
      icon={<Sparkle size={18} weight="duotone" />}
      title="AI keys and models"
      description="Email parsing, statement import and the assistant run on your own keys. Each kind of model has a default; pipeline steps can pick another in Jobs → Pipelines. Keys are encrypted and never shown again."
      aside={status}
    >
      {setup !== null && !hasChat && (
        <p className={styles.notice}>
          Without a chat model, bank emails can't become transactions and the assistant is off.
        </p>
      )}
      <AIProvidersPanel onChange={handleChange} readOnly={isDemoUser} />
      <p className={card.text}>
        Matching against similar past transactions uses Pennywise's own embedding model, not your keys.
      </p>
    </SettingsCard>
  );
}

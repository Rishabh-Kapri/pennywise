import { useCallback, useState } from 'react';
import { ArrowLeft, ArrowRight, LockSimple } from '@phosphor-icons/react';
import { useAppSelector } from '@/app/hooks';
import { selectIsDemoUser } from '@/features/auth/store/authSlice';
import type { AISetup } from '../../hooks/useAISetup';
import { AIProvidersPanel } from '../AIProvidersPanel';
import { usableModels } from '../../types';
import type { StepProps } from '../OnboardingWizard';
import { Button } from '@/components/common';
import styles from './steps.module.css';

export function AIStep({ onNext, onBack, busy }: StepProps) {
  const isDemo = useAppSelector(selectIsDemoUser);
  const [setup, setSetup] = useState<AISetup>({ providers: [], models: [] });
  const handleChange = useCallback((next: AISetup) => setSetup(next), []);
  // Email import and the assistant need a chat model on an enabled key.
  const hasProvider = usableModels(setup.providers, setup.models, 'chat').length > 0;

  return (
    <>
      <p className={styles.eyebrow}>Step 3 · Optional</p>
      <h1 className={styles.title}>Connect your AI provider</h1>
      <p className={styles.lead}>
        Pennywise uses an AI model to read your bank emails, import statements and answer questions about your money.
        Bring your own key: you pay your provider directly, usually a few rupees a month for email parsing.
      </p>

      <div className={styles.callout}>
        <LockSimple size={18} weight="bold" aria-hidden="true" />
        <span>
          Keys are encrypted before they're stored and are never shown again or sent back to your browser. They're only
          used for your own budgets.
        </span>
      </div>

      <div className={styles.section}>
        <AIProvidersPanel onChange={handleChange} readOnly={isDemo} />
      </div>

      {!hasProvider && (
        <div className={`${styles.callout} ${styles.calloutWarning}`}>
          Without a chat model, bank emails can't be turned into transactions and the assistant stays off. You can add
          one later in Settings → AI.
        </div>
      )}

      <div className={styles.actions}>
        <Button variant="ghost" size="lg" onClick={onBack} disabled={busy}>
          <ArrowLeft size={16} /> Back
        </Button>
        <span className={styles.spacer} />
        {!hasProvider && (
          <Button variant="ghost" size="lg" onClick={() => onNext({ skipped: true })} disabled={busy}>
            Skip
          </Button>
        )}
        <Button variant="primary" size="lg" onClick={() => onNext()} disabled={busy || !hasProvider}>
          Continue <ArrowRight size={16} />
        </Button>
      </div>
    </>
  );
}

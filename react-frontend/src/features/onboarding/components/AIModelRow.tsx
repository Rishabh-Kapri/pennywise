import type { ReactNode } from 'react';
import {
  CaretDown,
  CaretUp,
  CheckCircle,
  CircleNotch,
  Lightning,
  PencilSimple,
  Trash,
  WarningCircle,
} from '@phosphor-icons/react';
import { AI_PROVIDERS } from '../aiProviders';
import type { ModelActions } from '../hooks/useModelActions';
import { describeLimits } from '../listedModels';
import { describePricing } from '../modelPricing';
import { describePrivacy, privacyTasks } from '../modelPrivacy';
import type { AIModel, AIModelTestResult } from '../types';
import { RowIconButton } from './AIGroup';
import { ProviderMark } from './ProviderMark';
import panel from './AIProvidersPanel.module.css';
import styles from './AIList.module.css';

function StatusPill({
  testing,
  result,
  error,
  isVerified,
}: {
  testing: boolean;
  result?: AIModelTestResult;
  error?: string;
  isVerified: boolean;
}) {
  if (testing) {
    return (
      <span className={`${styles.pill} ${styles.pillNeutral}`}>
        <CircleNotch size={12} weight="bold" className={panel.spin} aria-hidden="true" />
        Testing
      </span>
    );
  }
  if (error) {
    return (
      <span className={`${styles.pill} ${styles.pillBad}`}>
        <WarningCircle size={12} weight="fill" aria-hidden="true" />
        Failing
      </span>
    );
  }
  if (isVerified) {
    return (
      <span className={`${styles.pill} ${styles.pillGood}`}>
        <CheckCircle size={12} weight="fill" aria-hidden="true" />
        Working{result?.latencyMs ? ` · ${(result.latencyMs / 1000).toFixed(1)}s` : ''}
      </span>
    );
  }
  return <span className={`${styles.pill} ${styles.pillNeutral}`}>Not tested</span>;
}

interface AIModelRowProps {
  /** Every model of its kind, in order. */
  list: AIModel[];
  index: number;
  actions: ModelActions;
  readOnly?: boolean;
  privacyOpen: boolean;
  onTogglePrivacy: () => void;
  onEdit: () => void;
  /** The privacy form, while it's open. */
  children: ReactNode;
}

export function AIModelRow({
  list,
  index,
  actions,
  readOnly,
  privacyOpen,
  onTogglePrivacy,
  onEdit,
  children,
}: AIModelRowProps) {
  const model = list[index];
  const result = actions.results[model.id];
  const isTesting = actions.testing === model.id;
  const error = result && !result.ok ? result.error : model.lastError;
  const details = [describePricing(model), describeLimits(model)].filter(Boolean).join(' · ');
  const privacy = describePrivacy(model);

  return (
    <li className={`${styles.row} ${model.enabled ? '' : styles.rowOff}`}>
      <ProviderMark provider={model.provider} />
      <div className={styles.rowText}>
        <span className={styles.rowTitle}>
          <span className={styles.slug}>{model.slug}</span>
          {model.isDefault && <span className={`${styles.pill} ${styles.pillAccent}`}>Default</span>}
          {!model.enabled && <span className={`${styles.pill} ${styles.pillNeutral}`}>Disabled</span>}
        </span>
        <span className={styles.rowMeta}>
          {AI_PROVIDERS[model.provider].label} key
          {model.endpoint ? ` · ${model.endpoint}` : ''}
          {details ? ` · ${details}` : ''}
        </span>
        {privacy && <span className={styles.rowMeta}>{privacy}</span>}
        {error && !isTesting && <span className={styles.rowError}>{error}</span>}
      </div>
      <div className={styles.rowStatus}>
        <StatusPill testing={isTesting} result={result} error={error} isVerified={!!model.lastVerifiedAt} />
      </div>
      {!readOnly && (
        <div className={styles.actions}>
          {!model.isDefault && model.enabled && (
            <button type="button" className={styles.textButton} onClick={() => actions.makeDefault(model)}>
              Make default
            </button>
          )}
          {privacyTasks(model.kind).length > 0 && (
            <button
              type="button"
              className={styles.textButton}
              aria-label={`Privacy for ${model.slug}`}
              aria-expanded={privacyOpen}
              onClick={onTogglePrivacy}
            >
              Privacy
            </button>
          )}
          <button type="button" className={styles.textButton} onClick={() => actions.toggle(model)}>
            {model.enabled ? 'Disable' : 'Enable'}
          </button>
          {!model.isDefault && list.length > 1 && (
            <>
              <RowIconButton
                label={`Move ${model.slug} up`}
                title="Move up"
                icon={<CaretUp size={16} />}
                disabled={index === 0 || list[index - 1].isDefault}
                onClick={() => actions.move(list, index, -1)}
              />
              <RowIconButton
                label={`Move ${model.slug} down`}
                title="Move down"
                icon={<CaretDown size={16} />}
                disabled={index === list.length - 1}
                onClick={() => actions.move(list, index, 1)}
              />
            </>
          )}
          <RowIconButton
            label={`Test ${model.slug}`}
            title="Test"
            icon={<Lightning size={16} />}
            disabled={actions.testing !== null}
            onClick={() => actions.test(model)}
          />
          <RowIconButton
            label={`Edit ${model.slug}`}
            title="Edit"
            icon={<PencilSimple size={16} />}
            onClick={onEdit}
          />
          <RowIconButton
            danger
            label={`Remove ${model.slug}`}
            title="Remove"
            icon={<Trash size={16} />}
            onClick={() => actions.remove(model)}
          />
        </div>
      )}
      {children}
    </li>
  );
}

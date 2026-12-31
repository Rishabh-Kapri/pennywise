import { useCallback, useEffect, useRef } from 'react';
import { CaretDownIcon } from '@phosphor-icons/react';
import { Link } from 'react-router-dom';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { selectSelectedBudget } from '@/features/budget/store/budgetSlice';
import { AI_PROVIDERS } from '@/features/onboarding/aiProviders';
import type { AIProviderName } from '@/features/onboarding/types';
import { useCloseOutside } from '@/hooks/useCloseOutside';
import {
  fetchAgentModels,
  selectAgentModels,
  selectCurrentAgentConversationId,
  selectSelectedAgentModelKey,
  setSelectedAgentModel,
} from '../store/agentSlice';
import { chosenModel, modelKey, shortModelName } from '../chatModels';
import styles from './ModelMenu.module.css';

interface ModelMenuProps {
  isOpen: boolean;
  setIsOpen: (isOpen: boolean) => void;
  disabled: boolean;
  /** The open conversation's metadata, which names the model it was held with. */
  metadata?: Record<string, unknown>;
}

/** Picks the model that answers. Opening a conversation picks the one it was held with. */
export function ModelMenu({ isOpen, setIsOpen, disabled, metadata }: ModelMenuProps) {
  const dispatch = useAppDispatch();
  const conversationId = useAppSelector(selectCurrentAgentConversationId);
  const selectedKey = useAppSelector(selectSelectedAgentModelKey);
  const models = useAppSelector(selectAgentModels);
  const budgetId = useAppSelector(selectSelectedBudget)?.id;
  const selected = chosenModel(models ?? [], selectedKey);
  const syncedConversation = useRef<string | null>(null);
  const menuRef = useCloseOutside<HTMLDivElement>(
    isOpen,
    useCallback(() => setIsOpen(false), [setIsOpen]),
  );

  // Again each time the menu opens or closes: one may have just been added in Settings.
  useEffect(() => {
    if (budgetId) void dispatch(fetchAgentModels());
  }, [dispatch, budgetId, isOpen]);

  const metadataModel = metadata?.model ?? metadata?.defaultModel;
  useEffect(() => {
    // Once per conversation, so a model picked after that stays picked.
    if (syncedConversation.current === conversationId) return;
    syncedConversation.current = conversationId;
    if (!conversationId) return;

    if (typeof metadataModel === 'string') dispatch(setSelectedAgentModel(metadataModel));
  }, [conversationId, dispatch, metadataModel]);

  return (
    <div ref={menuRef} className={styles.modelMenu}>
      <button
        type="button"
        className={styles.modelButton}
        aria-haspopup="menu"
        aria-expanded={isOpen}
        title={selected?.name}
        disabled={disabled}
        onClick={() => setIsOpen(!isOpen)}>
        <span>{selected ? shortModelName(selected) : models ? 'No model' : 'Model'}</span>
        <CaretDownIcon size={14} aria-hidden />
      </button>
      {isOpen && (
        <div className={styles.modelPopover} role="menu" aria-label="Agent model">
          {models?.length === 0 && (
            <p className={styles.modelEmpty}>
              No chat model is set up. The budget's owner can add one in{' '}
              <Link to="/settings?section=ai">Settings</Link>.
            </p>
          )}
          {models?.map((model) => (
            <button
              key={modelKey(model)}
              type="button"
              role="menuitemradio"
              aria-checked={model === selected}
              className={`${styles.modelOption} ${model === selected ? styles.modelOptionActive : ''}`}
              onClick={() => {
                if (disabled) return;
                dispatch(setSelectedAgentModel(modelKey(model)));
                setIsOpen(false);
              }}>
              <span>{model.name}</span>
              <small>{AI_PROVIDERS[model.provider as AIProviderName]?.label ?? model.provider}</small>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

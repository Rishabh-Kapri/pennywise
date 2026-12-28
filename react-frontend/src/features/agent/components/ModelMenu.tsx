import { useCallback, useEffect, useRef } from 'react';
import { CaretDownIcon } from '@phosphor-icons/react';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { useCloseOutside } from '@/hooks/useCloseOutside';
import {
  selectCurrentAgentConversationId,
  selectSelectedAgentModelKey,
  setSelectedAgentModel,
} from '../store/agentSlice';
import { AGENT_MODEL_OPTIONS } from '../store/agentModels';
import styles from './ModelMenu.module.css';

function modelKeyFromMetadata(model: unknown) {
  if (typeof model !== 'string') return undefined;
  const [provider, modelName] = model.split('/');
  if (!provider || !modelName) return undefined;
  return AGENT_MODEL_OPTIONS.find((option) => option.provider === provider && option.modelName === modelName)?.key;
}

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
  const selected = AGENT_MODEL_OPTIONS.find((option) => option.key === selectedKey) ?? AGENT_MODEL_OPTIONS[0];
  const syncedConversation = useRef<string | null>(null);
  const menuRef = useCloseOutside<HTMLDivElement>(
    isOpen,
    useCallback(() => setIsOpen(false), [setIsOpen]),
  );

  const metadataModel = metadata?.model ?? metadata?.defaultModel;
  useEffect(() => {
    // Once per conversation, so a model picked after that stays picked.
    if (syncedConversation.current === conversationId) return;
    syncedConversation.current = conversationId;
    if (!conversationId) return;

    const modelKey = modelKeyFromMetadata(metadataModel);
    if (modelKey && modelKey !== selectedKey) dispatch(setSelectedAgentModel(modelKey));
  }, [conversationId, dispatch, metadataModel, selectedKey]);

  return (
    <div ref={menuRef} className={styles.modelMenu}>
      <button
        type="button"
        className={styles.modelButton}
        aria-haspopup="menu"
        aria-expanded={isOpen}
        title={selected.label}
        disabled={disabled}
        onClick={() => setIsOpen(!isOpen)}>
        <span>{selected.shortLabel ?? selected.label}</span>
        <CaretDownIcon size={14} aria-hidden />
      </button>
      {isOpen && (
        <div className={styles.modelPopover} role="menu" aria-label="Agent model">
          {AGENT_MODEL_OPTIONS.map((option) => (
            <button
              key={option.key}
              type="button"
              role="menuitem"
              className={`${styles.modelOption} ${option.key === selectedKey ? styles.modelOptionActive : ''}`}
              onClick={() => {
                if (disabled) return;
                dispatch(setSelectedAgentModel(option.key));
                setIsOpen(false);
              }}>
              {option.label}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

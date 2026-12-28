import { useCallback } from 'react';
import { ChatsIcon, TrashIcon } from '@phosphor-icons/react';
import { useAppSelector } from '@/app/hooks';
import { useCloseOutside } from '@/hooks/useCloseOutside';
import { formatUsd } from '@/utils/format';
import { selectAgentChatHistory, selectCurrentAgentConversationId } from '../store/agentSlice';
import type { AgentChatHistoryItem } from '../types/agent.types';
import styles from './ChatHistoryMenu.module.css';

interface ChatHistoryMenuProps {
  isOpen: boolean;
  setIsOpen: (isOpen: boolean) => void;
  isSending: boolean;
  isDeleting: boolean;
  onSelect: (conversationId: string) => void;
  onDelete: (conversation: AgentChatHistoryItem) => void;
}

export function ChatHistoryMenu({ isOpen, setIsOpen, isSending, isDeleting, onSelect, onDelete }: ChatHistoryMenuProps) {
  const chatHistory = useAppSelector(selectAgentChatHistory);
  const currentConversationId = useAppSelector(selectCurrentAgentConversationId);
  const usageByConversation = useAppSelector((state) => state.agent.usageByConversation);
  const menuRef = useCloseOutside<HTMLDivElement>(
    isOpen,
    useCallback(() => setIsOpen(false), [setIsOpen]),
  );

  return (
    <div ref={menuRef} className={styles.historyMenu}>
      <button
        type="button"
        className={styles.historyButton}
        aria-label="Open chat history"
        aria-haspopup="menu"
        aria-expanded={isOpen}
        title="Chat history"
        disabled={isSending || chatHistory.length === 0}
        onClick={() => setIsOpen(!isOpen)}>
        <ChatsIcon size={17} aria-hidden />
      </button>
      {isOpen && (
        <div className={styles.historyPopover} role="menu" aria-label="Chat history">
          {chatHistory.map((conversation) => {
            const cost = usageByConversation[conversation.id]?.costMicros;
            const isCurrent = conversation.id === currentConversationId;
            return (
              <div
                key={conversation.id}
                className={`${styles.historyRow} ${isCurrent ? styles.historyOptionActive : ''}`}>
                <button
                  type="button"
                  role="menuitem"
                  className={styles.historyOption}
                  onClick={() => onSelect(conversation.id)}>
                  <span className={styles.historyTitle}>{conversation.title}</span>
                  {cost !== undefined && <span className={styles.historyCost}>{formatUsd(cost)}</span>}
                </button>
                <button
                  type="button"
                  className={styles.historyDeleteButton}
                  aria-label={`Delete ${conversation.title}`}
                  disabled={isDeleting}
                  onClick={(event) => {
                    event.stopPropagation();
                    if (!isSending) onDelete(conversation);
                  }}>
                  <TrashIcon size={15} aria-hidden />
                </button>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}

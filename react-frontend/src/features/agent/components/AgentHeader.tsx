import type { ReactNode } from 'react';
import { ArrowsInIcon, ArrowsOutIcon, PlusIcon, RobotIcon, XIcon } from '@phosphor-icons/react';
import { useAppSelector } from '@/app/hooks';
import { IconButton } from '@/components/common';
import { selectConversationUsage, selectCurrentAgentConversationId } from '../store/agentSlice';
import { usageText, usageTitle } from '../usageText';
import styles from './AgentHeader.module.css';

interface AgentHeaderProps {
  title: string;
  isMaximized: boolean;
  isStarting: boolean;
  historyMenu: ReactNode;
  onToggleMaximized: () => void;
  onNewChat: () => void;
  onClose: () => void;
}

export function AgentHeader({
  title,
  isMaximized,
  isStarting,
  historyMenu,
  onToggleMaximized,
  onNewChat,
  onClose,
}: AgentHeaderProps) {
  const conversationId = useAppSelector(selectCurrentAgentConversationId);
  const usage = useAppSelector((state) => selectConversationUsage(state, conversationId));
  const maximizeLabel = isMaximized ? 'Restore chat window' : 'Maximize chat window';

  return (
    <header className={styles.header}>
      <div className={styles.agentMark}>
        <RobotIcon size={20} />
      </div>
      <div className={styles.headerText}>
        <h2 id="agent-chat-title">{title}</h2>
        {usage && usageText(usage) && (
          <span className={styles.headerUsage} title={usageTitle(usage, 'This chat')}>
            {usageText(usage)} this chat
          </span>
        )}
      </div>
      <div className={styles.headerActions}>
        <IconButton
          label={maximizeLabel}
          variant="secondary"
          size="sm"
          title={maximizeLabel}
          icon={isMaximized ? <ArrowsInIcon size={17} /> : <ArrowsOutIcon size={17} />}
          onClick={onToggleMaximized}
        />
        {historyMenu}
        <IconButton
          label="Start new chat"
          variant="secondary"
          size="sm"
          title="Start new chat"
          disabled={isStarting}
          icon={<PlusIcon size={17} />}
          onClick={onNewChat}
        />
        <IconButton
          label="Close agent chat"
          variant="secondary"
          size="sm"
          icon={<XIcon size={18} />}
          onClick={onClose}
        />
      </div>
    </header>
  );
}

import { useCallback, useEffect, useRef } from 'react';
import { CopyIcon } from '@phosphor-icons/react';
import { useAppSelector } from '@/app/hooks';
import type { ModelUsage } from '@/features/jobs/types/job.types';
import { AGENT_STREAM_EVENT, AgentMessageKind } from '../protocol';
import { selectAgentMessages, selectRunUsage } from '../store/agentSlice';
import type { AgentChatMessage } from '../types/agent.types';
import { usageText, usageTitle } from '../usageText';
import { AgentMessageBody } from './AgentMessageBody';
import styles from './AgentMessages.module.css';

/** How near the bottom still counts as following the answer. */
const FOLLOW_THRESHOLD_PX = 48;

const THINKING: AgentChatMessage = {
  id: 'agent-response-loader',
  role: 'assistant',
  eventName: AgentMessageKind.loading,
  text: '',
};

const PENNY_EVENTS: string[] = [AGENT_STREAM_EVENT, ...Object.values(AgentMessageKind)];

function senderLabel(eventName: string) {
  return PENNY_EVENTS.includes(eventName) ? 'Penny' : eventName.replace(/^agent::chat::/, '');
}

function Answer({ message, usage }: { message: AgentChatMessage; usage?: ModelUsage }) {
  const isError = message.eventName === AgentMessageKind.error;
  return (
    <div className={`${styles.agentMessage} ${isError ? styles.errorMessage : ''}`}>
      <span className={styles.messageLabel}>
        {senderLabel(message.eventName ?? AgentMessageKind.message)}
      </span>
      <AgentMessageBody message={message} />
      {message.text.trim() && (
        <button
          type="button"
          className={styles.copyMessageButton}
          aria-label="Copy answer"
          onClick={() => void navigator.clipboard.writeText(message.text)}>
          <CopyIcon size={14} /> Copy
        </button>
      )}
      {usage && usageText(usage) && (
        <span className={styles.messageUsage} title={usageTitle(usage, 'This answer')}>
          {usageText(usage)}
        </span>
      )}
    </div>
  );
}

interface AgentMessagesProps {
  isOpen: boolean;
  /** Shows a placeholder until the first word of the answer. */
  isThinking: boolean;
}

/** The conversation, scrolled along with the answer unless the reader has scrolled up. */
export function AgentMessages({ isOpen, isThinking }: AgentMessagesProps) {
  const messages = useAppSelector(selectAgentMessages);
  const runUsage = useAppSelector(selectRunUsage);
  const listRef = useRef<HTMLDivElement | null>(null);
  const isFollowing = useRef(true);

  const scrollToBottom = useCallback(() => {
    const list = listRef.current;
    if (list) list.scrollTop = list.scrollHeight;
  }, []);

  const handleScroll = () => {
    const list = listRef.current;
    if (!list) return;
    const distanceFromBottom = list.scrollHeight - list.scrollTop - list.clientHeight;
    isFollowing.current = distanceFromBottom <= FOLLOW_THRESHOLD_PX;
  };

  useEffect(() => {
    if (!isOpen) return;
    isFollowing.current = true;
    window.requestAnimationFrame(scrollToBottom);
  }, [isOpen, scrollToBottom]);

  useEffect(() => {
    if (isOpen && isFollowing.current) scrollToBottom();
  }, [messages, isOpen, scrollToBottom, isThinking]);

  // An answer can be several messages (tools, then text); its cost goes under the last.
  const lastOfRun = new Map<string, string>();
  for (const message of messages) {
    if (message.role === 'assistant' && message.runId) lastOfRun.set(message.runId, message.id);
  }
  const usageUnder = ({ id, runId }: AgentChatMessage) =>
    runId && lastOfRun.get(runId) === id ? runUsage[runId] : undefined;

  const shown = isThinking ? [...messages, THINKING] : messages;

  return (
    <div ref={listRef} className={styles.messages} onScroll={handleScroll}>
      {shown.length === 0 && <div className={styles.emptyState}>ask questions about your budget</div>}
      {shown.map((message) =>
        message.role === 'user' ? (
          <div key={message.id} className={styles.userMessage}>
            <p>{message.text}</p>
          </div>
        ) : (
          <Answer key={message.id} message={message} usage={usageUnder(message)} />
        ),
      )}
    </div>
  );
}

import { useEffect, useState } from 'react';
import { SparkleIcon } from '@phosphor-icons/react';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { selectSelectedBudget } from '@/features/budget/store/budgetSlice';
import { useAgentRun } from '../hooks/useAgentRun';
import { useComposer } from '../hooks/useComposer';
import {
  clearAgentChat,
  deleteAgentConversation,
  fetchAgentConversationMessages,
  fetchAgentConversationUsage,
  listAgentConversations,
  selectAgentChatHistory,
  selectAgentConversation,
  selectCurrentAgentConversationId,
} from '../store/agentSlice';
import type { AgentChatHistoryItem } from '../types/agent.types';
import { AgentComposer } from './AgentComposer';
import { AgentHeader } from './AgentHeader';
import { AgentMessages } from './AgentMessages';
import { ChatHistoryMenu } from './ChatHistoryMenu';
import { DeleteChatDialog } from './DeleteChatDialog';
import { ModelMenu } from './ModelMenu';
import styles from './AgentChat.module.css';

const DEFAULT_TITLE = 'Penny Agent';

/** The panel that talks to Penny: which chat is open, and which of its menus. */
export function AgentChat() {
  const dispatch = useAppDispatch();
  const chatHistory = useAppSelector(selectAgentChatHistory);
  const conversationId = useAppSelector(selectCurrentAgentConversationId);
  const budgetId = useAppSelector(selectSelectedBudget)?.id;
  const hasBudget = Boolean(budgetId);
  const conversation = conversationId ? chatHistory.find((chat) => chat.id === conversationId) : undefined;

  const [title, setTitle] = useState(conversation?.title ?? DEFAULT_TITLE);
  const [isOpen, setIsOpen] = useState(false);
  const [isMaximized, setIsMaximized] = useState(false);
  const [isHistoryOpen, setIsHistoryOpen] = useState(false);
  const [isModelOpen, setIsModelOpen] = useState(false);
  const [chatToDelete, setChatToDelete] = useState<AgentChatHistoryItem | null>(null);
  const [isDeleting, setIsDeleting] = useState(false);

  const run = useAgentRun(setTitle);
  const { isSending, stopWaiting, finishedCount } = run;
  const composer = useComposer({ isOpen, isSending, hasBudget });

  useEffect(() => {
    setTitle(conversation?.title ?? DEFAULT_TITLE);
  }, [conversation?.title]);

  // Escape closes one thing at a time, the topmost first.
  useEffect(() => {
    if (!isOpen) return;

    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return;
      if (chatToDelete && !isDeleting) {
        setChatToDelete(null);
      } else if (isHistoryOpen) {
        setIsHistoryOpen(false);
      } else if (isModelOpen) {
        setIsModelOpen(false);
      } else {
        stopWaiting();
        setIsOpen(false);
        setIsMaximized(false);
      }
    };

    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [chatToDelete, isDeleting, isHistoryOpen, isModelOpen, isOpen, stopWaiting]);

  useEffect(() => {
    if (isOpen && budgetId) dispatch(listAgentConversations());
  }, [dispatch, isOpen, budgetId]);

  // What the open conversation and each of its answers cost; again after an
  // answer finishes (its model calls are recorded before the stream closes).
  useEffect(() => {
    if (isOpen && conversationId) dispatch(fetchAgentConversationUsage(conversationId));
  }, [dispatch, isOpen, conversationId, finishedCount]);

  const close = () => {
    stopWaiting();
    setIsOpen(false);
    setIsMaximized(false);
  };

  const submit = (message: string) => {
    const text = message.trim();
    if (!text || isSending || !hasBudget) return;
    composer.clearForAnswer();
    setIsHistoryOpen(false);
    void run.send(text);
  };

  /** Opens a past chat, or an empty one. */
  const openChat = (id?: string) => {
    if (isSending) return;
    run.reset();
    setIsHistoryOpen(false);
    setIsModelOpen(false);
    composer.setValue('');
    if (!id) {
      dispatch(clearAgentChat());
      return;
    }
    dispatch(selectAgentConversation(id));
    dispatch(fetchAgentConversationMessages(id));
  };

  const confirmDelete = async () => {
    if (!chatToDelete || isDeleting) return;
    setIsDeleting(true);
    try {
      run.flush();
      await dispatch(deleteAgentConversation(chatToDelete.id)).unwrap();
      setChatToDelete(null);
      setIsHistoryOpen(false);
      stopWaiting();
    } finally {
      setIsDeleting(false);
    }
  };

  return (
    <aside
      className={`${styles.agentPanel} ${isOpen ? styles.agentPanelOpen : ''} ${isOpen && isMaximized ? styles.agentPanelMaximized : ''}`}
      aria-label="Penny Agent chat">
      {!isOpen && (
        <button
          type="button"
          className={styles.launcher}
          aria-expanded={isOpen}
          aria-controls="agent-chat-panel"
          onClick={() => setIsOpen(true)}>
          <SparkleIcon size={18} />
          <span>Ask Penny</span>
        </button>
      )}

      <section
        id="agent-chat-panel"
        className={`${styles.panelCard} ${isOpen ? styles.panelCardOpen : ''}`}
        aria-hidden={!isOpen}>
        <AgentHeader
          title={title}
          isMaximized={isMaximized}
          isSending={isSending}
          onToggleMaximized={() => setIsMaximized((value) => !value)}
          onNewChat={() => openChat()}
          onClose={close}
          historyMenu={
            <ChatHistoryMenu
              isOpen={isHistoryOpen}
              setIsOpen={setIsHistoryOpen}
              isSending={isSending}
              isDeleting={isDeleting}
              onSelect={openChat}
              onDelete={setChatToDelete}
            />
          }
        />

        <AgentMessages isOpen={isOpen} isThinking={run.isThinking} />

        {run.phase && (
          <div className={styles.runStatus} role="status">
            <span>{run.phase}</span>
            {run.canCancel && (
              <button type="button" onClick={() => void run.cancel()} disabled={run.isCancelling}>
                {run.isCancelling ? 'Stopping…' : 'Stop'}
              </button>
            )}
          </div>
        )}

        {isOpen && <AgentComposer
          value={composer.value}
          onChange={composer.setValue}
          inputRef={composer.inputRef}
          hasBudget={hasBudget}
          isSending={isSending}
          onSubmit={submit}
          modelMenu={
            <ModelMenu
              isOpen={isModelOpen}
              setIsOpen={setIsModelOpen}
              disabled={isSending || !hasBudget}
              metadata={conversation?.metadata}
            />
          }
        />}
      </section>

      {chatToDelete && (
        <DeleteChatDialog
          title={chatToDelete.title}
          isDeleting={isDeleting}
          onCancel={() => setChatToDelete(null)}
          onConfirm={() => void confirmDelete()}
        />
      )}
    </aside>
  );
}

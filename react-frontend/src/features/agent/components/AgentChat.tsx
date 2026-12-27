import { lazy, Suspense, useCallback, useEffect, useLayoutEffect, useRef, useState, type FormEvent, type KeyboardEvent as ReactKeyboardEvent, type MouseEvent } from 'react';
import {
  CaretDownIcon,
  ChatsIcon,
  CopyIcon,
  ArrowsOutIcon,
  ArrowsInIcon,
  PlusIcon,
  RobotIcon as Bot,
  PaperPlaneRightIcon as Send,
  SparkleIcon as Sparkles,
  TrashIcon,
  XIcon,
} from '@phosphor-icons/react';
import { useAppDispatch, useAppSelector } from '@/app/hooks';
import { AGENT_MODEL_OPTIONS, appendAgentEvent, appendAgentMessagePart, appendAgentReasoningDelta, appendAgentTextDelta, clearAgentChat, createAgentRun, deleteAgentConversation, fetchAgentConversationMessages, fetchAgentConversationUsage, listAgentConversations, selectConversationUsage, selectRunUsage, selectAgentChatHistory, selectAgentCreateRunLoading, selectAgentMessages, selectCurrentAgentConversationId, selectAgentConversation, selectSelectedAgentModelKey, setSelectedAgentModel, updateAgentConversationTitle } from '@/features/agent/store/agentSlice';
import { selectSelectedBudget } from '@/features/budget/store/budgetSlice';
import type { WebSocketMessage } from '@/features/websocket/events';
import { AGENT_STREAM_EVENT, AgentMessageKind, conversationIdFromRoom, subscribeAgentMessages } from '../protocol';
import type { AgentChatHistoryItem, AgentChatMessage, AgentEventMessageData, MessagePart } from '@/features/agent/types/agent.types';
import { LoadingState } from '@/utils';
import { apiClient, ApiError } from '@/utils/api';
import { formatTokens, formatUsd } from '@/utils/format';
import type { ModelUsage } from '@/features/jobs/types/job.types';
import { Button } from '@/components/common';
import styles from './AgentChat.module.css';

/** "$0.0031 · 4.2k tokens", or the tokens alone when no cost was reported. */
function usageText(usage: ModelUsage): string {
  const tokens = (usage.inputTokens ?? 0) + (usage.outputTokens ?? 0);
  const parts = [
    usage.costMicros !== undefined ? formatUsd(usage.costMicros) : null,
    tokens > 0 ? `${formatTokens(tokens)} tokens` : null,
  ].filter(Boolean);
  return parts.join(' · ');
}

function usageTitle(usage: ModelUsage, what: string): string {
  const cost = usage.costMicros !== undefined ? formatUsd(usage.costMicros) : 'cost not reported';
  return `${what}: ${cost}, ${formatTokens(usage.inputTokens ?? 0)} in / ${formatTokens(usage.outputTokens ?? 0)} out over ${usage.calls} model calls${usage.model ? ` (${usage.model})` : ''}`;
}

const SUGGESTIONS = ['Summarize my spending', 'Find unusual transactions', 'Help plan next month'];
const AGENT_ERROR_FALLBACK_TEXT = 'Penny ran into an error while responding. Please try again.';
const TEXT_DELTA_CHARS_PER_SECOND = 90;
const TEXT_DELTA_MAX_FRAME_CHARS = 8;
const AUTO_SCROLL_BOTTOM_THRESHOLD_PX = 48;

function copyText(text: string) {
  void navigator.clipboard.writeText(text);
}

function parseAgentStreamData(data: unknown) {
  if (typeof data === 'string') {
    try {
      const parsed = JSON.parse(data) as unknown;
      if (typeof parsed === 'string') {
        return parseAgentStreamData(parsed);
      }
      return parsed && typeof parsed === 'object' ? parsed as AgentEventMessageData : null;
    } catch {
      return null;
    }
  }

  if (data && typeof data === 'object') {
    return data as AgentEventMessageData;
  }

  return null;
}

function formatAgentEventData(data: unknown): string {
  const parsed = parseAgentStreamData(data);
  if (!parsed) {
    return typeof data === 'string' ? data : '';
  }

  const payload = parsed as Record<string, unknown>;
  const value = payload.message ?? payload.text ?? payload.delta ?? payload.content;
  if (typeof value === 'string') {
    return value;
  }

  return JSON.stringify(parsed);
}

function agentStreamMessageId(data: AgentEventMessageData | null) {
  if (!data) {
    return undefined;
  }

  const fallbackMessageId = (data as { messageId?: unknown }).messageId;
  if (typeof data.id === 'string' && data.id) {
    return data.id;
  }
  if (typeof fallbackMessageId === 'string' && fallbackMessageId) {
    return fallbackMessageId;
  }
  return undefined;
}

function agentMessageLabel(eventName: string) {
  if (
    eventName === AGENT_STREAM_EVENT ||
    Object.values(AgentMessageKind).includes(eventName as (typeof AgentMessageKind)[keyof typeof AgentMessageKind])
  ) {
    return 'Penny';
  }

  return eventName.replace(/^agent::chat::/, '');
}

const AgentMarkdown = lazy(() => import('./AgentMarkdown'));

function MarkdownAgentText({ text }: { text: string }) {
  return (
    <Suspense fallback={<div className={styles.markdownMessage}>{text}</div>}>
      <AgentMarkdown text={text} />
    </Suspense>
  );
}

function messagePartText(part: MessagePart) {
  if (typeof part.content === 'string') {
    return part.content;
  }
  if (typeof part.result === 'string') {
    return part.result;
  }
  return '';
}

function modelKeyFromMetadataModel(metadataModel: unknown) {
  if (typeof metadataModel !== 'string') {
    return undefined;
  }

  const [provider, modelName] = metadataModel.split('/');
  if (!provider || !modelName) {
    return undefined;
  }

  return AGENT_MODEL_OPTIONS.find((option) => option.provider === provider && option.modelName === modelName)?.key;
}

function AgentToolPart({ part }: { part: MessagePart }) {
  const displayName = part.displayName?.trim() || part.name?.trim() || 'Used tool';
  const summary = part.summary?.trim();
  const isPending = part.status === 'pending';

  const details = typeof part.result === 'string' ? part.result : part.result == null ? '' : JSON.stringify(part.result, null, 2);
  return (
    <details className={`${styles.toolPart} ${isPending ? styles.toolPartPending : ''}`}>
      <summary className={styles.toolPartHeader}>
        <Sparkles size={14} weight="fill" className={styles.toolIcon} aria-hidden="true" />
        <span className={styles.toolText}>
          <span className={styles.toolName}>{displayName}</span>
          {summary && <span className={styles.toolSummary}>{summary}</span>}
        </span>
      </summary>
      {!isPending && details && <pre className={styles.toolDetails}>{details}</pre>}
    </details>
  );
}

function streamToolMessage(value: unknown) {
  return value && typeof value === 'object' ? value as Record<string, unknown> : {};
}

function toolCallStartPart(message: unknown): MessagePart {
  const toolMessage = streamToolMessage(message);
  return {
    type: 'TOOL_CALL',
    id: typeof toolMessage.id === 'string' ? toolMessage.id : undefined,
    name: typeof toolMessage.name === 'string' ? toolMessage.name : undefined,
    displayName: typeof toolMessage.displayName === 'string' ? toolMessage.displayName : 'Using tool',
    status: 'pending',
  };
}

function AgentMessageBody({ message }: { message: AgentChatMessage }) {
  if (message.eventName === AgentMessageKind.loading) {
    return (
      <div className={styles.loadingMessage}>
        <span className={styles.loadingSpinner} aria-hidden />
        <span className={styles.loadingText}>Thinking</span>
      </div>
    );
  }

  if (!message.parts?.length) {
    return <MarkdownAgentText text={message.text} />;
  }

  const hasTextPart = message.parts.some((part) => part.type.toUpperCase() === 'TEXT');

  return (
    <div className={styles.messageParts}>
      {message.text.trim() && !hasTextPart && <MarkdownAgentText text={message.text} />}
      {message.parts.map((part, index) => {
        const partType = part.type.toUpperCase();
        const key = part.id ?? `${message.id}-${index}`;

        if (partType === 'TOOL_CALL') {
          return <AgentToolPart key={key} part={part} />;
        }

        if (partType === 'TEXT') {
          const text = messagePartText(part);
          return text ? <MarkdownAgentText key={key} text={text} /> : null;
        }

        if (partType === 'REASONING') {
          return <details key={key} className={styles.reasoningPart}>
            <summary>Reasoning summary</summary>
            <MarkdownAgentText text={messagePartText(part)} />
          </details>;
        }

        return null;
      })}
    </div>
  );
}

export function AgentChat() {
  const dispatch = useAppDispatch();
  const agentMessages = useAppSelector(selectAgentMessages);
  const chatHistory = useAppSelector(selectAgentChatHistory);
  const createRunLoading = useAppSelector(selectAgentCreateRunLoading);
  const currentConversationId = useAppSelector(selectCurrentAgentConversationId);
  const selectedModelKey = useAppSelector(selectSelectedAgentModelKey);
  const selectedBudget = useAppSelector(selectSelectedBudget);
  const conversationUsage = useAppSelector((state) => selectConversationUsage(state, currentConversationId));
  const runUsage = useAppSelector(selectRunUsage);
  const usageByConversation = useAppSelector((state) => state.agent.usageByConversation);
  // Bumped when an answer finishes, so its cost is loaded.
  const [usageVersion, setUsageVersion] = useState(0);
  const [isOpen, setIsOpen] = useState(false);
  const [isMaximized, setIsMaximized] = useState(false);
  const [isHistoryOpen, setIsHistoryOpen] = useState(false);
  const [isModelOpen, setIsModelOpen] = useState(false);
  const [composerValue, setComposerValue] = useState('');
  const [isAwaitingAgentResponse, setIsAwaitingAgentResponse] = useState(false);
  const [isRunActive, setIsRunActive] = useState(false);
  const [activeRunId, setActiveRunId] = useState<string | null>(null);
  const [isCancelling, setIsCancelling] = useState(false);
  const [runPhase, setRunPhase] = useState('Working');
  const [conversationToDelete, setConversationToDelete] = useState<AgentChatHistoryItem | null>(null);
  const [isDeletingConversation, setIsDeletingConversation] = useState(false);
  const messagesRef = useRef<HTMLDivElement | null>(null);
  const composerInputRef = useRef<HTMLTextAreaElement | null>(null);
  const historyMenuRef = useRef<HTMLDivElement | null>(null);
  const modelMenuRef = useRef<HTMLDivElement | null>(null);
  const shouldRefocusComposerRef = useRef(false);
  const pendingTextDeltaRef = useRef('');
  const pendingTextDeltaMessageIdRef = useRef<string | undefined>(undefined);
  const metadataSyncedConversationRef = useRef<string | null>(null);
  const textDeltaAnimationFrameRef = useRef<number | null>(null);
  const textDeltaFrameTimeRef = useRef<number | null>(null);
  const textDeltaCharBudgetRef = useRef(0);
  const shouldAutoScrollRef = useRef(true);
  const isSending = createRunLoading === LoadingState.PENDING || isRunActive;
  const hasSelectedBudget = Boolean(selectedBudget?.id);
  const lastMessage = agentMessages[agentMessages.length - 1];
  const shouldShowResponseLoader = isAwaitingAgentResponse && lastMessage?.role === 'user';
  const displayedAgentMessages = shouldShowResponseLoader
    ? [
        ...agentMessages,
        {
          id: 'agent-response-loader',
          role: 'assistant' as const,
          eventName: AgentMessageKind.loading,
          text: '',
        },
      ]
    : agentMessages;
  // An answer can be several messages (tools, then text); its cost goes under the last.
  const lastOfRun = new Map<string, string>();
  for (const message of agentMessages) {
    if (message.role === 'assistant' && message.runId) lastOfRun.set(message.runId, message.id);
  }
  const selectedConversation = currentConversationId
    ? chatHistory.find((conversation) => conversation.id === currentConversationId)
    : undefined;
  const selectedModel = AGENT_MODEL_OPTIONS.find((option) => option.key === selectedModelKey) ?? AGENT_MODEL_OPTIONS[0];
  const [headerTitle, setHeaderTitle] = useState(selectedConversation?.title ?? 'Penny Agent');
  const canOpenHistory = !isSending && chatHistory.length > 0;
  const canOpenModels = !isSending && hasSelectedBudget;
  const deleteConversationTitle = conversationToDelete?.title?.trim() || 'this chat';

  const focusComposerInput = useCallback(() => {
    if (!isOpen || !hasSelectedBudget) {
      return;
    }

    window.requestAnimationFrame(() => {
      composerInputRef.current?.focus();
    });
  }, [hasSelectedBudget, isOpen]);

  useEffect(() => {
    const composer = composerInputRef.current;
    // Reading scrollHeight lays out the whole page, so not while the panel is closed.
    if (!composer || !isOpen) return;
    composer.style.height = 'auto';
    composer.style.height = `${Math.min(composer.scrollHeight, 160)}px`;
  }, [composerValue, isOpen]);

  const scrollMessagesToBottom = useCallback(() => {
    const messages = messagesRef.current;
    if (!messages) {
      return;
    }

    messages.scrollTop = messages.scrollHeight;
  }, []);

  const handleMessagesScroll = useCallback(() => {
    const messages = messagesRef.current;
    if (!messages) {
      return;
    }

    const distanceFromBottom = messages.scrollHeight - messages.scrollTop - messages.clientHeight;
    shouldAutoScrollRef.current = distanceFromBottom <= AUTO_SCROLL_BOTTOM_THRESHOLD_PX;
  }, []);

  const appendTextDelta = useCallback(
    (text: string, messageId?: string) => {
      if (!text) {
        return;
      }

      dispatch(appendAgentTextDelta({ text, messageId }));
    },
    [dispatch],
  );

  const animateTextDelta = useCallback(
    (timestamp: number) => {
      const previousTimestamp = textDeltaFrameTimeRef.current ?? timestamp;
      const elapsedMs = Math.min(timestamp - previousTimestamp, 100);
      textDeltaFrameTimeRef.current = timestamp;
      textDeltaCharBudgetRef.current += (elapsedMs / 1000) * TEXT_DELTA_CHARS_PER_SECOND;

      const pendingText = pendingTextDeltaRef.current;
      if (pendingText && textDeltaCharBudgetRef.current >= 1) {
        const charCount = Math.min(
          pendingText.length,
          Math.floor(textDeltaCharBudgetRef.current),
          TEXT_DELTA_MAX_FRAME_CHARS,
        );

        pendingTextDeltaRef.current = pendingText.slice(charCount);
        textDeltaCharBudgetRef.current -= charCount;
        appendTextDelta(pendingText.slice(0, charCount), pendingTextDeltaMessageIdRef.current);
      }

      if (pendingTextDeltaRef.current) {
        textDeltaAnimationFrameRef.current = window.requestAnimationFrame(animateTextDelta);
        return;
      }

      textDeltaAnimationFrameRef.current = null;
      textDeltaFrameTimeRef.current = null;
      textDeltaCharBudgetRef.current = 0;
    },
    [appendTextDelta],
  );

  const scheduleTextDeltaAnimation = useCallback(() => {
    if (textDeltaAnimationFrameRef.current !== null) {
      return;
    }

    textDeltaAnimationFrameRef.current = window.requestAnimationFrame(animateTextDelta);
  }, [animateTextDelta]);

  const flushPendingTextDelta = useCallback(() => {
    if (textDeltaAnimationFrameRef.current !== null) {
      window.cancelAnimationFrame(textDeltaAnimationFrameRef.current);
      textDeltaAnimationFrameRef.current = null;
    }

    const text = pendingTextDeltaRef.current;
    pendingTextDeltaRef.current = '';
    textDeltaFrameTimeRef.current = null;
    textDeltaCharBudgetRef.current = 0;
    appendTextDelta(text, pendingTextDeltaMessageIdRef.current);
    pendingTextDeltaMessageIdRef.current = undefined;
  }, [appendTextDelta]);

  useEffect(() => {
    setHeaderTitle(selectedConversation?.title ?? 'Penny Agent');
  }, [selectedConversation?.title]);

  useEffect(() => {
    if (!isOpen) return;

    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        if (conversationToDelete && !isDeletingConversation) {
          setConversationToDelete(null);
          return;
        }
        if (isHistoryOpen) {
          setIsHistoryOpen(false);
          return;
        }
        if (isModelOpen) {
          setIsModelOpen(false);
          return;
        }
        setIsAwaitingAgentResponse(false);
        setIsOpen(false);
        setIsMaximized(false);
      }
    };

    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [conversationToDelete, isDeletingConversation, isHistoryOpen, isModelOpen, isOpen]);

  useEffect(() => {
    if (!isHistoryOpen) return;

    const handlePointerDown = (event: PointerEvent) => {
      if (!historyMenuRef.current?.contains(event.target as Node)) {
        setIsHistoryOpen(false);
      }
    };

    window.addEventListener('pointerdown', handlePointerDown);
    return () => window.removeEventListener('pointerdown', handlePointerDown);
  }, [isHistoryOpen]);

  useEffect(() => {
    if (!isModelOpen) return;

    const handlePointerDown = (event: PointerEvent) => {
      if (!modelMenuRef.current?.contains(event.target as Node)) {
        setIsModelOpen(false);
      }
    };

    window.addEventListener('pointerdown', handlePointerDown);
    return () => window.removeEventListener('pointerdown', handlePointerDown);
  }, [isModelOpen]);

  // Keep the subscription (and its buffered text) when the POST returns
  // the ID. Ignore delayed events from a run that has already stopped.
  const currentRun = useRef({ isRunActive, activeRunId });
  useLayoutEffect(() => {
    currentRun.current = { isRunActive, activeRunId };
  }, [isRunActive, activeRunId]);

  useEffect(() => {
    const handleAgentEvent = (message: WebSocketMessage) => {
      const parsedMsgData = parseAgentStreamData(message.data);
      if (parsedMsgData?.runId && parsedMsgData.type !== 'title_update') {
        const { isRunActive, activeRunId } = currentRun.current;
        if (!isRunActive || (activeRunId && activeRunId !== parsedMsgData.runId)) return;
      }
      const streamMessageId = agentStreamMessageId(parsedMsgData);

      if (message.eventName === AGENT_STREAM_EVENT && parsedMsgData?.type === 'text_delta') {
        setRunPhase('Writing answer');
        const text = typeof parsedMsgData.message === 'string' ? parsedMsgData.message : '';
        if (
          pendingTextDeltaRef.current &&
          pendingTextDeltaMessageIdRef.current &&
          streamMessageId &&
          pendingTextDeltaMessageIdRef.current !== streamMessageId
        ) {
          flushPendingTextDelta();
        }
        pendingTextDeltaMessageIdRef.current = streamMessageId;
        pendingTextDeltaRef.current += text;
        scheduleTextDeltaAnimation();
        return;
      }

      if (message.eventName === AGENT_STREAM_EVENT && parsedMsgData?.type === 'reasoning_delta') {
        flushPendingTextDelta();
        setRunPhase('Reasoning');
        dispatch(appendAgentReasoningDelta({
          messageId: streamMessageId,
          text: typeof parsedMsgData.message === 'string' ? parsedMsgData.message : '',
        }));
        return;
      }

      if (message.eventName === AGENT_STREAM_EVENT && parsedMsgData?.type === 'tool_call_start') {
        flushPendingTextDelta();
        const toolMessage = streamToolMessage(parsedMsgData.message);
        setRunPhase(`Using ${typeof toolMessage.name === 'string' ? toolMessage.name : 'tool'}`);
        dispatch(appendAgentMessagePart({
          messageId: streamMessageId,
          part: toolCallStartPart(parsedMsgData.message),
        }));
        return;
      }

      if (
        message.eventName === AGENT_STREAM_EVENT &&
        parsedMsgData?.type === 'tool_call' &&
        parsedMsgData.message &&
        typeof parsedMsgData.message === 'object'
      ) {
        flushPendingTextDelta();
        setRunPhase('Working');
        const toolMessage = streamToolMessage(parsedMsgData.message);
        dispatch(appendAgentMessagePart({
          messageId: streamMessageId,
          part: {
            type: 'TOOL_CALL',
            id: typeof toolMessage.id === 'string' ? toolMessage.id : undefined,
            name: typeof toolMessage.name === 'string' ? toolMessage.name : undefined,
            displayName: typeof toolMessage.displayName === 'string' ? toolMessage.displayName : undefined,
            summary: typeof toolMessage.summary === 'string' ? toolMessage.summary : undefined,
            result: toolMessage.result,
            status: 'completed',
          },
        }));
        return;
      }

      if (message.eventName === AGENT_STREAM_EVENT && parsedMsgData?.type === 'error') {
        flushPendingTextDelta();
        setIsRunActive(false);
        setActiveRunId(null);
        setRunPhase('Failed');
        const errorText =
          typeof parsedMsgData.message === 'string' && parsedMsgData.message.trim()
            ? parsedMsgData.message
            : AGENT_ERROR_FALLBACK_TEXT;
        dispatch(appendAgentEvent({ eventName: AgentMessageKind.error, text: errorText }));
        return;
      }

      if (message.eventName === AGENT_STREAM_EVENT && (parsedMsgData?.type === 'run_completed' || parsedMsgData?.type === 'run_cancelled')) {
        setIsAwaitingAgentResponse(false);
        flushPendingTextDelta();
        setIsRunActive(false);
        setActiveRunId(null);
        setRunPhase(parsedMsgData.type === 'run_cancelled' ? 'Stopped' : 'Finished');
        setUsageVersion((v) => v + 1);
        return;
      }

      if (message.eventName === AGENT_STREAM_EVENT && parsedMsgData?.type === 'title_update') {
        const title = parsedMsgData.message as string;
        setHeaderTitle(title);
        const conversationId = conversationIdFromRoom(message.roomId) ?? message.streamId ?? currentConversationId;
        if (conversationId) {
          dispatch(updateAgentConversationTitle({ conversationId, title }));
        }
        return;
      }

      const text = formatAgentEventData(message.data);
      flushPendingTextDelta();
      dispatch(appendAgentEvent({ eventName: message.eventName, text }));
    };

    const unsubscribe = subscribeAgentMessages(handleAgentEvent);
    return () => {
      unsubscribe();
      if (textDeltaAnimationFrameRef.current !== null) {
        window.cancelAnimationFrame(textDeltaAnimationFrameRef.current);
        textDeltaAnimationFrameRef.current = null;
      }
      pendingTextDeltaRef.current = '';
      pendingTextDeltaMessageIdRef.current = undefined;
      textDeltaFrameTimeRef.current = null;
      textDeltaCharBudgetRef.current = 0;
    };
  }, [
    dispatch,
    flushPendingTextDelta,
    scheduleTextDeltaAnimation,
    currentConversationId,
  ]);

  useEffect(() => {
    if (!isOpen) return;

    shouldAutoScrollRef.current = true;
    window.requestAnimationFrame(scrollMessagesToBottom);
    focusComposerInput();
  }, [focusComposerInput, isOpen, scrollMessagesToBottom]);

  useEffect(() => {
    if (!shouldRefocusComposerRef.current || isSending) {
      return;
    }

    shouldRefocusComposerRef.current = false;
    focusComposerInput();
  }, [focusComposerInput, isSending]);

  useEffect(() => {
    if (!isOpen || !selectedBudget?.id) return;

    dispatch(listAgentConversations());
  }, [dispatch, isOpen, selectedBudget?.id]);

  // What the open conversation and each of its answers cost; again after an
  // answer finishes (its model calls are recorded before the stream closes).
  useEffect(() => {
    if (!isOpen || !currentConversationId) return;
    dispatch(fetchAgentConversationUsage(currentConversationId));
  }, [dispatch, isOpen, currentConversationId, usageVersion]);

  useEffect(() => {
    if (!currentConversationId) {
      metadataSyncedConversationRef.current = null;
      return;
    }

    if (metadataSyncedConversationRef.current === currentConversationId) {
      return;
    }

    const metadataModel = selectedConversation?.metadata?.model ?? selectedConversation?.metadata?.defaultModel;
    const modelKey = modelKeyFromMetadataModel(metadataModel);
    metadataSyncedConversationRef.current = currentConversationId;

    if (modelKey && modelKey !== selectedModelKey) {
      dispatch(setSelectedAgentModel(modelKey));
    }
  }, [
    currentConversationId,
    dispatch,
    selectedConversation?.metadata?.defaultModel,
    selectedConversation?.metadata?.model,
    selectedModelKey,
  ]);

  useEffect(() => {
    if (!isOpen || !shouldAutoScrollRef.current) return;

    scrollMessagesToBottom();
  }, [agentMessages, isOpen, scrollMessagesToBottom, shouldShowResponseLoader]);

  useEffect(() => {
    if (!isAwaitingAgentResponse) {
      return;
    }

    if (createRunLoading === LoadingState.ERROR) {
      setIsAwaitingAgentResponse(false);
      return;
    }

    if (
      lastMessage?.role === 'assistant' &&
      (lastMessage.text.trim() || (lastMessage.parts?.length ?? 0) > 0 || lastMessage.eventName === AgentMessageKind.error)
    ) {
      setIsAwaitingAgentResponse(false);
    }
  }, [createRunLoading, isAwaitingAgentResponse, lastMessage]);

  const submitMessage = useCallback(
    async (message: string) => {
      const trimmedMessage = message.trim();
      if (!trimmedMessage || isSending || !hasSelectedBudget) {
        return;
      }

      setComposerValue('');
      shouldRefocusComposerRef.current = true;
      focusComposerInput();
      setIsHistoryOpen(false);
      setIsAwaitingAgentResponse(true);
      setIsRunActive(true);
      setActiveRunId(null);
      setRunPhase('Working');
      try {
        const run = await dispatch(
          createAgentRun({
            message: trimmedMessage,
            conversationId: currentConversationId ?? undefined,
          }),
        ).unwrap();
        if (run.status === 'COMPLETED' || run.status === 'FAILED' || run.status === 'CANCELLED') {
          setIsRunActive(false);
          setRunPhase(run.status === 'COMPLETED' ? 'Finished' : run.status === 'CANCELLED' ? 'Stopped' : 'Failed');
        } else {
          setActiveRunId(run.id);
        }
      } catch {
        setIsRunActive(false);
        setRunPhase('Failed');
      }
    },
    [currentConversationId, dispatch, focusComposerInput, hasSelectedBudget, isSending],
  );

  // Stream events can be lost during a disconnect. Check the durable run
  // until a terminal event or a status response completes this request.
  useEffect(() => {
    if (!activeRunId || activeRunId === '00000000-0000-0000-0000-000000000000') return;
    let ended = false;
    let timer: number;
    const check = async () => {
      try {
        const run = await apiClient.get<{ status: string; conversationId?: string }>(`agent/runs/${activeRunId}`);
        if (ended) return;
        if (['COMPLETED', 'FAILED', 'CANCELLED'].includes(run.status)) {
          flushPendingTextDelta();
          setIsAwaitingAgentResponse(false);
          setIsRunActive(false);
          setActiveRunId(null);
          setRunPhase(run.status === 'COMPLETED' ? 'Finished' : run.status === 'CANCELLED' ? 'Stopped' : 'Failed');
          setUsageVersion((v) => v + 1);
          if (run.conversationId) dispatch(fetchAgentConversationMessages(run.conversationId));
          return;
        }
      } catch (error) {
        if (!ended && error instanceof ApiError && [403, 404].includes(error.status)) {
          setIsRunActive(false);
          setIsAwaitingAgentResponse(false);
          setActiveRunId(null);
          setRunPhase('This answer is no longer available.');
          return;
        }
        // Retry after the connection returns.
      }
      if (!ended) timer = window.setTimeout(check, 5000);
    };
    timer = window.setTimeout(check, 5000);
    return () => { ended = true; window.clearTimeout(timer); };
  }, [activeRunId, dispatch, flushPendingTextDelta]);

  const cancelRun = useCallback(async () => {
    if (!activeRunId || isCancelling) return;
    if (activeRunId === '00000000-0000-0000-0000-000000000000') {
      setRunPhase('The server returned no run ID. Stop is unavailable.');
      setIsRunActive(false);
      setIsAwaitingAgentResponse(false);
      setActiveRunId(null);
      return;
    }
    setIsCancelling(true);
    try {
      const run = await apiClient.post<{ status: string }>(`agent/runs/${activeRunId}/cancel`, {});
      flushPendingTextDelta();
      setIsRunActive(false);
      setActiveRunId(null);
      setIsAwaitingAgentResponse(false);
      setRunPhase(run.status === 'COMPLETED' ? 'Finished' : run.status === 'FAILED' ? 'Failed' : 'Stopped');
    } catch {
      setRunPhase('Could not stop run');
    } finally {
      setIsCancelling(false);
    }
  }, [activeRunId, flushPendingTextDelta, isCancelling]);

  const handleSubmit = useCallback(
    (event: FormEvent<HTMLFormElement>) => {
      event.preventDefault();
      submitMessage(composerValue);
    },
    [composerValue, submitMessage],
  );

  const handleComposerKeyDown = useCallback((event: ReactKeyboardEvent<HTMLTextAreaElement>) => {
    if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing) {
      event.preventDefault();
      void submitMessage(composerValue);
    }
  }, [composerValue, submitMessage]);

  const handleNewChat = useCallback(() => {
    if (isSending) {
      return;
    }

    flushPendingTextDelta();
    setIsHistoryOpen(false);
    setIsModelOpen(false);
    setComposerValue('');
    setIsAwaitingAgentResponse(false);
    setRunPhase('');
    dispatch(clearAgentChat());
  }, [dispatch, flushPendingTextDelta, isSending]);

  const handleSelectChat = useCallback(
    (conversationId: string) => {
      if (isSending) {
        return;
      }

      flushPendingTextDelta();
      setIsHistoryOpen(false);
      setIsModelOpen(false);
      setComposerValue('');
      setIsAwaitingAgentResponse(false);
      setRunPhase('');
      if (!conversationId) {
        dispatch(clearAgentChat());
        return;
      }

      dispatch(selectAgentConversation(conversationId));
      dispatch(fetchAgentConversationMessages(conversationId));
    },
    [dispatch, flushPendingTextDelta, isSending],
  );

  const handleRequestDeleteConversation = useCallback(
    (event: MouseEvent<HTMLButtonElement>, conversation: AgentChatHistoryItem) => {
      event.stopPropagation();
      if (isSending || isDeletingConversation) {
        return;
      }

      setConversationToDelete(conversation);
    },
    [isDeletingConversation, isSending],
  );

  const handleCancelDeleteConversation = useCallback(() => {
    if (isDeletingConversation) {
      return;
    }

    setConversationToDelete(null);
  }, [isDeletingConversation]);

  const handleConfirmDeleteConversation = useCallback(async () => {
    if (!conversationToDelete || isDeletingConversation) {
      return;
    }

    setIsDeletingConversation(true);
    try {
      flushPendingTextDelta();
      await dispatch(deleteAgentConversation(conversationToDelete.id)).unwrap();
      setConversationToDelete(null);
      setIsHistoryOpen(false);
      setIsAwaitingAgentResponse(false);
    } finally {
      setIsDeletingConversation(false);
    }
  }, [conversationToDelete, dispatch, flushPendingTextDelta, isDeletingConversation]);

  const handleSelectModel = useCallback(
    (modelKey: string) => {
      if (isSending || !hasSelectedBudget) {
        return;
      }

      dispatch(setSelectedAgentModel(modelKey));
      setIsModelOpen(false);
    },
    [dispatch, hasSelectedBudget, isSending],
  );

  return (
    <aside className={`${styles.agentPanel} ${isOpen ? styles.agentPanelOpen : ''} ${isOpen && isMaximized ? styles.agentPanelMaximized : ''}`} aria-label="Penny Agent chat">
      {!isOpen && (
        <button
          type="button"
          className={styles.launcher}
          aria-expanded={isOpen}
          aria-controls="agent-chat-panel"
          onClick={() => setIsOpen(true)}>
          <Sparkles size={18} />
          <span>Ask Penny</span>
        </button>
      )}

      <section
        id="agent-chat-panel"
        className={`${styles.panelCard} ${isOpen ? styles.panelCardOpen : ''}`}
        aria-hidden={!isOpen}>
        <header className={styles.header}>
          <div className={styles.agentMark}>
            <Bot size={20} />
          </div>
          <div className={styles.headerText}>
            <h2 id="agent-chat-title">{headerTitle}</h2>
            {conversationUsage && usageText(conversationUsage) && (
              <span className={styles.headerUsage} title={usageTitle(conversationUsage, 'This chat')}>
                {usageText(conversationUsage)} this chat
              </span>
            )}
          </div>
          <div className={styles.headerActions}>
            <Button
              variant="secondary"
              size="sm"
              iconOnly
              aria-label={isMaximized ? 'Restore chat window' : 'Maximize chat window'}
              title={isMaximized ? 'Restore chat window' : 'Maximize chat window'}
              onClick={() => setIsMaximized((value) => !value)}>
              {isMaximized ? <ArrowsInIcon size={17} /> : <ArrowsOutIcon size={17} />}
            </Button>
            <div ref={historyMenuRef} className={styles.historyMenu}>
              <button
                type="button"
                className={styles.historyButton}
                aria-label="Open chat history"
                aria-haspopup="menu"
                aria-expanded={isHistoryOpen}
                title="Chat history"
                disabled={!canOpenHistory}
                onClick={() => setIsHistoryOpen((open) => !open)}>
                <ChatsIcon size={17} aria-hidden />
              </button>
              {isHistoryOpen && (
                <div className={styles.historyPopover} role="menu" aria-label="Chat history">
                  {chatHistory.map((conversation) => (
                    <div
                      key={conversation.id}
                      className={`${styles.historyRow} ${conversation.id === currentConversationId ? styles.historyOptionActive : ''
                        }`}
                    >
                      <button
                        type="button"
                        role="menuitem"
                        className={styles.historyOption}
                        onClick={() => handleSelectChat(conversation.id)}>
                        <span className={styles.historyTitle}>{conversation.title}</span>
                        {usageByConversation[conversation.id]?.costMicros !== undefined && (
                          <span className={styles.historyCost}>
                            {formatUsd(usageByConversation[conversation.id].costMicros!)}
                          </span>
                        )}
                      </button>
                      <button
                        type="button"
                        className={styles.historyDeleteButton}
                        aria-label={`Delete ${conversation.title}`}
                        disabled={isDeletingConversation}
                        onClick={(event) => handleRequestDeleteConversation(event, conversation)}>
                        <TrashIcon size={15} aria-hidden />
                      </button>
                    </div>
                  ))}
                </div>
              )}
            </div>
            <Button
              variant="secondary"
              size="sm"
              iconOnly
              aria-label="Start new chat"
              title="Start new chat"
              disabled={isSending}
              onClick={handleNewChat}>
              <PlusIcon size={17} />
            </Button>
            <Button
              variant="secondary"
              size="sm"
              iconOnly
              aria-label="Close agent chat"
              onClick={() => {
                setIsAwaitingAgentResponse(false);
                setIsOpen(false);
                setIsMaximized(false);
              }}>
              <XIcon size={18} />
            </Button>
          </div>
        </header>

        <div ref={messagesRef} className={styles.messages} onScroll={handleMessagesScroll}>
          {displayedAgentMessages.length === 0 && <div className={styles.emptyState}>ask questions about your budget</div>}
          {displayedAgentMessages.map((message) => (
            <div
              key={message.id}
              className={
                message.role === 'user'
                  ? styles.userMessage
                  : `${styles.agentMessage} ${message.eventName === AgentMessageKind.error ? styles.errorMessage : ''}`
              }>

              {message.role === 'assistant' && (
                <span className={styles.messageLabel}>
                  {agentMessageLabel(message.eventName ?? AgentMessageKind.message)}
                </span>
              )}
              {message.role === 'assistant' ? <AgentMessageBody message={message} /> : <p>{message.text}</p>}
              {message.role === 'assistant' && message.text.trim() && <button type="button"
                className={styles.copyMessageButton} aria-label="Copy answer"
                onClick={() => copyText(message.text)}><CopyIcon size={14} /> Copy</button>}
              {message.role === 'assistant' && message.runId && lastOfRun.get(message.runId) === message.id
                && runUsage[message.runId] && usageText(runUsage[message.runId]) && (
                <span className={styles.messageUsage} title={usageTitle(runUsage[message.runId], 'This answer')}>
                  {usageText(runUsage[message.runId])}
                </span>
              )}
            </div>
          ))}
        </div>

        {runPhase && <div className={styles.runStatus} role="status">
          <span>{runPhase}</span>
          {isRunActive && activeRunId && <button type="button" onClick={() => void cancelRun()} disabled={isCancelling}>
            {isCancelling ? 'Stopping…' : 'Stop'}
          </button>}
        </div>}

        <div className={styles.suggestions} aria-label="Suggested prompts">
          {SUGGESTIONS.map((suggestion) => (
            <button
              key={suggestion}
              type="button"
              className={styles.suggestionButton}
              disabled={isSending || !hasSelectedBudget}
              onClick={() => submitMessage(suggestion)}>
              {suggestion}
            </button>
          ))}
        </div>

        <form className={styles.composer} onSubmit={handleSubmit}>
          {isOpen && <textarea
            ref={composerInputRef}
            rows={1}
            placeholder={hasSelectedBudget ? 'How can I help you today?' : 'Select a budget to chat'}
            aria-label="Message Penny Agent"
            value={composerValue}
            disabled={isSending || !hasSelectedBudget}
            onChange={(event) => setComposerValue(event.target.value)}
            onKeyDown={handleComposerKeyDown}
          />}
          <div className={styles.composerFooter}>
            <span className={styles.composerHint}>Enter to send · Shift+Enter for newline</span>
            <div ref={modelMenuRef} className={styles.modelMenu}>
              <button
                type="button"
                className={styles.modelButton}
                aria-haspopup="menu"
                aria-expanded={isModelOpen}
                title={selectedModel.label}
                disabled={!canOpenModels}
                onClick={() => setIsModelOpen((open) => !open)}>
                <span>{selectedModel.shortLabel ?? selectedModel.label}</span>
                <CaretDownIcon size={14} aria-hidden />
              </button>
              {isModelOpen && (
                <div className={styles.modelPopover} role="menu" aria-label="Agent model">
                  {AGENT_MODEL_OPTIONS.map((modelOption) => (
                    <button
                      key={modelOption.key}
                      type="button"
                      role="menuitem"
                      className={`${styles.modelOption} ${modelOption.key === selectedModelKey ? styles.modelOptionActive : ''
                        }`}
                      onClick={() => handleSelectModel(modelOption.key)}>
                      {modelOption.label}
                    </button>
                  ))}
                </div>
              )}
            </div>
            <button
              type="submit"
              className={styles.sendButton}
              aria-label="Send message"
              disabled={isSending || !hasSelectedBudget || !composerValue.trim()}>
              <Send size={17} />
            </button>
          </div>
        </form>
      </section>
      {conversationToDelete && (
        <div className={styles.confirmOverlay} role="presentation">
          <div
            className={styles.confirmDialog}
            role="dialog"
            aria-modal="true"
            aria-labelledby="delete-agent-chat-title">
            <h3 id="delete-agent-chat-title">Delete chat?</h3>
            <p>This will remove "{deleteConversationTitle}" from your chat history.</p>
            <div className={styles.confirmActions}>
              <Button
                variant="secondary"
                size="sm"
                disabled={isDeletingConversation}
                onClick={handleCancelDeleteConversation}>
                Cancel
              </Button>
              <Button
                variant="danger"
                size="sm"
                disabled={isDeletingConversation}
                onClick={handleConfirmDeleteConversation}>
                {isDeletingConversation ? 'Deleting...' : 'Delete'}
              </Button>
            </div>
          </div>
        </div>
      )}
    </aside>
  );
}

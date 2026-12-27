import { lazy, Suspense } from 'react';
import { SparkleIcon } from '@phosphor-icons/react';
import { AgentMessageKind } from '../protocol';
import type { AgentChatMessage, MessagePart } from '../types/agent.types';
import markdown from './AgentMarkdown.module.css';
import styles from './AgentMessageBody.module.css';

const AgentMarkdown = lazy(() => import('./AgentMarkdown'));

function Markdown({ text }: { text: string }) {
  return (
    <Suspense fallback={<div className={markdown.markdownMessage}>{text}</div>}>
      <AgentMarkdown text={text} />
    </Suspense>
  );
}

function partText(part: MessagePart) {
  if (typeof part.content === 'string') return part.content;
  return typeof part.result === 'string' ? part.result : '';
}

function resultText(result: unknown) {
  if (typeof result === 'string') return result;
  return result == null ? '' : JSON.stringify(result, null, 2);
}

function ToolPart({ part }: { part: MessagePart }) {
  const summary = part.summary?.trim();
  const isPending = part.status === 'pending';
  const details = resultText(part.result);

  return (
    <details className={`${styles.toolPart} ${isPending ? styles.toolPartPending : ''}`}>
      <summary className={styles.toolPartHeader}>
        <SparkleIcon size={14} weight="fill" className={styles.toolIcon} aria-hidden="true" />
        <span className={styles.toolText}>
          <span className={styles.toolName}>
            {part.displayName?.trim() || part.name?.trim() || 'Used tool'}
          </span>
          {summary && <span className={styles.toolSummary}>{summary}</span>}
        </span>
      </summary>
      {!isPending && details && <pre className={styles.toolDetails}>{details}</pre>}
    </details>
  );
}

/** What the assistant wrote and did: text, reasoning and tool calls, in order. */
export function AgentMessageBody({ message }: { message: AgentChatMessage }) {
  if (message.eventName === AgentMessageKind.loading) {
    return (
      <div className={styles.loadingMessage}>
        <span className={styles.loadingSpinner} aria-hidden />
        <span className={styles.loadingText}>Thinking</span>
      </div>
    );
  }

  if (!message.parts?.length) return <Markdown text={message.text} />;

  const hasTextPart = message.parts.some((part) => part.type.toUpperCase() === 'TEXT');

  return (
    <div className={styles.messageParts}>
      {message.text.trim() && !hasTextPart && <Markdown text={message.text} />}
      {message.parts.map((part, index) => {
        const key = part.id ?? `${message.id}-${index}`;
        const text = partText(part);

        switch (part.type.toUpperCase()) {
          case 'TOOL_CALL':
            return <ToolPart key={key} part={part} />;
          case 'TEXT':
            return text ? <Markdown key={key} text={text} /> : null;
          case 'REASONING':
            return (
              <details key={key} className={styles.reasoningPart}>
                <summary>Reasoning summary</summary>
                <Markdown text={text} />
              </details>
            );
          default:
            return null;
        }
      })}
    </div>
  );
}

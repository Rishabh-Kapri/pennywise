import { useState } from 'react';
import { ActivityIndicator, Pressable, StyleSheet, View } from 'react-native';
import { ChevronDown, ChevronRight, Sparkles } from 'lucide-react-native';
import Markdown from 'react-native-markdown-display';
import { layout } from '../../../components/layout';
import { AppText } from '../../../components/AppText';
import { colors, radii, spacing } from '../../../theme';
import { messagePartText } from '../store/conversationMessages';
import type { AgentChatMessage, MessagePart } from '../types';
import {
  AGENT_CHAT_STREAM_EVENT,
  AGENT_ERROR_EVENT,
  AGENT_LOADING_EVENT,
  AGENT_NAME,
  TEXT_DELTA_EVENT
} from '../agentEvents';

function agentMessageLabel(eventName: string) {
  if (eventName === AGENT_ERROR_EVENT) {
    return 'Error';
  }

  if (
    eventName === TEXT_DELTA_EVENT ||
    eventName === AGENT_CHAT_STREAM_EVENT ||
    eventName === 'agent::chat::message' ||
    eventName === 'agent::chat::tool_call' ||
    eventName === 'agent::chat::tool_call_start'
  ) {
    return AGENT_NAME;
  }

  return eventName.replace(/^agent::chat::/, '');
}

function AgentToolPart({ part }: { part: MessagePart }) {
  const displayName = part.displayName?.trim() || part.name?.trim() || 'Used tool';
  const summary = part.isPending ? 'Working' : part.summary?.trim();

  return (
    <View style={[styles.toolPart, part.isPending && layout.tintPrimary]}>
      <Sparkles size={14} color={colors.primary} />
      <View style={layout.grow}>
        <AppText weight="medium" style={styles.toolName}>
          {displayName}
        </AppText>
        {summary && summary !== displayName ? (
          <AppText muted style={styles.toolSummary}>
            {summary}
          </AppText>
        ) : null}
      </View>
    </View>
  );
}

/**
 * Agent replies arrive as markdown — lists, bold, tables. Rendering them as
 * plain text showed the literal asterisks, so assistant text goes through a
 * renderer styled from the app's own tokens. User text stays plain: we wrote
 * it, and it should never be interpreted as markup.
 */
function AgentMarkdown({ text }: { text: string }) {
  return <Markdown style={markdownStyles}>{text}</Markdown>;
}

/** What the model thought before it answered, folded away. */
function AgentReasoningPart({ text }: { text: string }) {
  const [isOpen, setIsOpen] = useState(false);
  const Chevron = isOpen ? ChevronDown : ChevronRight;

  return (
    <View style={layout.gapXs}>
      <Pressable
        accessibilityRole="button"
        accessibilityState={{ expanded: isOpen }}
        hitSlop={8}
        style={styles.reasoningToggle}
        onPress={() => setIsOpen(!isOpen)}
      >
        <Chevron size={14} color={colors.muted} />
        <AppText muted style={styles.loadingText}>Thinking</AppText>
      </Pressable>
      {isOpen ? <AppText muted style={styles.toolSummary}>{text.trim()}</AppText> : null}
    </View>
  );
}

function AgentMessageBody({ message }: { message: AgentChatMessage }) {
  if (message.eventName === AGENT_LOADING_EVENT) {
    return (
      <View style={styles.loadingMessage}>
        <ActivityIndicator size="small" color={colors.primary} />
        <AppText muted style={styles.loadingText}>
          Thinking
        </AppText>
      </View>
    );
  }

  if (message.eventName === AGENT_ERROR_EVENT) {
    return <AppText style={styles.errorMessageText}>{message.text}</AppText>;
  }

  if (!message.parts?.length) {
    return <AgentMarkdown text={message.text} />;
  }

  const hasTextPart = message.parts.some((part) => part.type.toUpperCase() === 'TEXT');

  return (
    <View style={layout.gapSm}>
      {message.text.trim() && !hasTextPart ? <AgentMarkdown text={message.text} /> : null}
      {message.parts.map((part, index) => {
        const partType = part.type.toUpperCase();
        const key = part.id ?? `${message.id}-${index}`;

        if (partType === 'TOOL_CALL') {
          return <AgentToolPart key={key} part={part} />;
        }

        if (partType === 'REASONING') {
          const text = messagePartText(part);
          return text.trim() ? <AgentReasoningPart key={key} text={text} /> : null;
        }

        if (partType === 'NOTE') {
          return (
            <View key={key} style={[layout.dividerTop, styles.note]}>
              <AppText muted style={styles.toolSummary}>{messagePartText(part)}</AppText>
            </View>
          );
        }

        if (partType === 'TEXT') {
          const text = messagePartText(part);
          return text ? <AgentMarkdown key={key} text={text} /> : null;
        }

        return null;
      })}
    </View>
  );
}

export function ChatMessage({ message }: { message: AgentChatMessage }) {
  const isUser = message.role === 'user';
  const isError = message.eventName === AGENT_ERROR_EVENT;
  // Steps fill the bubble instead of widening it, so on their own they'd be squeezed.
  const hasSteps = message.parts?.some((part) => part.type.toUpperCase() !== 'TEXT');

  return (
    <View
      style={[
        styles.messageBubble,
        isUser ? styles.userMessage : styles.agentMessage,
        !isUser && hasSteps && styles.withSteps,
        isError && layout.tintDanger
      ]}
    >
      {!isUser ? (
        <AppText weight="bold" style={[styles.messageLabel, isError && layout.textDanger]}>
          {agentMessageLabel(message.eventName ?? 'agent::chat::message')}
        </AppText>
      ) : null}
      {isUser ? <AppText style={styles.userMessageText}>{message.text}</AppText> : <AgentMessageBody message={message} />}
    </View>
  );
}

/**
 * Markdown rendered with the app's own tokens rather than the library's
 * light-theme defaults, which are unreadable on the dark canvas.
 */
const markdownStyles = StyleSheet.create({
  body: {
    color: colors.text,
    fontSize: 15,
    lineHeight: 21
  },
  paragraph: {
    marginTop: 0,
    marginBottom: spacing.sm
  },
  heading1: { color: colors.text, fontSize: 19, lineHeight: 25, fontWeight: '700', marginBottom: spacing.xs },
  heading2: { color: colors.text, fontSize: 17, lineHeight: 23, fontWeight: '600', marginBottom: spacing.xs },
  heading3: { color: colors.text, fontSize: 15, lineHeight: 21, fontWeight: '600', marginBottom: spacing.xs },
  strong: { fontWeight: '700', color: colors.text },
  em: { fontStyle: 'italic' },
  link: { color: colors.primary },
  bullet_list: { marginBottom: spacing.sm },
  ordered_list: { marginBottom: spacing.sm },
  list_item: { marginBottom: 2 },
  bullet_list_icon: { color: colors.primary },
  ordered_list_icon: { color: colors.primary },
  code_inline: {
    backgroundColor: colors.surfaceStrong,
    color: colors.text,
    borderWidth: 0,
    borderRadius: radii.sm,
    paddingHorizontal: 5,
    fontFamily: 'monospace',
    fontSize: 13
  },
  code_block: {
    backgroundColor: colors.surfaceStrong,
    color: colors.text,
    borderWidth: 0,
    borderRadius: radii.md,
    padding: spacing.md,
    fontFamily: 'monospace',
    fontSize: 13
  },
  fence: {
    backgroundColor: colors.surfaceStrong,
    color: colors.text,
    borderWidth: 0,
    borderRadius: radii.md,
    padding: spacing.md,
    fontFamily: 'monospace',
    fontSize: 13
  },
  blockquote: {
    backgroundColor: colors.surfaceStrong,
    borderLeftWidth: 3,
    borderLeftColor: colors.primary,
    borderRadius: radii.sm,
    paddingHorizontal: spacing.md,
    paddingVertical: spacing.sm,
    marginLeft: 0
  },
  hr: { backgroundColor: colors.border, height: StyleSheet.hairlineWidth },
  table: { borderColor: colors.border, borderRadius: radii.sm },
  thead: { backgroundColor: colors.surfaceStrong },
  th: { padding: spacing.sm },
  tr: { borderColor: colors.border },
  td: { padding: spacing.sm }
});

const styles = StyleSheet.create({
  messageBubble: {
    maxWidth: '86%',
    paddingHorizontal: spacing.lg,
    paddingVertical: spacing.md,
    borderRadius: 20
  },
  agentMessage: {
    alignSelf: 'flex-start',
    borderTopLeftRadius: 6,
    backgroundColor: colors.surface
  },
  withSteps: {
    width: '86%'
  },
  userMessage: {
    alignSelf: 'flex-end',
    borderTopRightRadius: 6,
    backgroundColor: colors.primary
  },
  messageLabel: {
    marginBottom: spacing.xs,
    color: colors.muted,
    fontSize: 12,
    lineHeight: 16,
    textTransform: 'uppercase'
  },
  userMessageText: {
    color: colors.onPrimary,
    lineHeight: 21
  },
  loadingMessage: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.sm,
    minHeight: 24
  },
  loadingText: {
    fontSize: 14,
    lineHeight: 18
  },
  reasoningToggle: {
    flexDirection: 'row',
    alignItems: 'center',
    gap: spacing.xs
  },
  toolPart: {
    flexDirection: 'row',
    alignItems: 'flex-start',
    gap: spacing.sm,
    padding: spacing.sm,
    borderRadius: radii.sm,
    backgroundColor: colors.surfaceStrong
  },
  toolName: {
    fontSize: 14,
    lineHeight: 18
  },
  toolSummary: {
    fontSize: 13,
    lineHeight: 18
  },
  note: {
    paddingTop: spacing.sm
  },
  errorMessageText: {
    color: colors.danger,
    fontSize: 15,
    lineHeight: 21
  }
});

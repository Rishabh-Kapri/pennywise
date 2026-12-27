import type { FormEvent, KeyboardEvent, ReactNode, RefObject } from 'react';
import { PaperPlaneRightIcon } from '@phosphor-icons/react';
import styles from './AgentComposer.module.css';

const SUGGESTIONS = ['Summarize my spending', 'Find unusual transactions', 'Help plan next month'];

interface AgentComposerProps {
  value: string;
  onChange: (value: string) => void;
  inputRef: RefObject<HTMLTextAreaElement | null>;
  hasBudget: boolean;
  isSending: boolean;
  modelMenu: ReactNode;
  onSubmit: (message: string) => void;
}

export function AgentComposer({
  value,
  onChange,
  inputRef,
  hasBudget,
  isSending,
  modelMenu,
  onSubmit,
}: AgentComposerProps) {
  const disabled = isSending || !hasBudget;

  const handleSubmit = (event: FormEvent) => {
    event.preventDefault();
    onSubmit(value);
  };

  const handleKeyDown = (event: KeyboardEvent) => {
    if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing) handleSubmit(event);
  };

  return (
    <>
      <div className={styles.suggestions} aria-label="Suggested prompts">
        {SUGGESTIONS.map((suggestion) => (
          <button
            key={suggestion}
            type="button"
            className={styles.suggestionButton}
            disabled={disabled}
            onClick={() => onSubmit(suggestion)}>
            {suggestion}
          </button>
        ))}
      </div>

      <form className={styles.composer} onSubmit={handleSubmit}>
        <textarea
          ref={inputRef}
          rows={1}
          placeholder={hasBudget ? 'How can I help you today?' : 'Select a budget to chat'}
          aria-label="Message Penny Agent"
          value={value}
          disabled={disabled}
          onChange={(event) => onChange(event.target.value)}
          onKeyDown={handleKeyDown}
        />
        <div className={styles.composerFooter}>
          <span className={styles.composerHint}>Enter to send · Shift+Enter for newline</span>
          {modelMenu}
          <button
            type="submit"
            className={styles.sendButton}
            aria-label="Send message"
            disabled={disabled || !value.trim()}>
            <PaperPlaneRightIcon size={17} />
          </button>
        </div>
      </form>
    </>
  );
}

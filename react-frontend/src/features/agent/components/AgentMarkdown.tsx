import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import styles from './AgentMarkdown.module.css';

/** An answer's markdown. Its own chunk: the parser is larger than the rest of the chat. */
export default function AgentMarkdown({ text }: { text: string }) {
  return (
    <div className={styles.markdownMessage}>
      <ReactMarkdown
        skipHtml
        remarkPlugins={[remarkGfm]}
        components={{
          table: ({ children }) => <div className={styles.tableScroll}><table>{children}</table></div>,
          pre: ({ children }) => (
            <div className={styles.codeBlock}>
              <button type="button" className={styles.copyCodeButton} onClick={(event) => {
                void navigator.clipboard.writeText(event.currentTarget.nextElementSibling?.textContent ?? '');
              }}>Copy code</button>
              <pre>{children}</pre>
            </div>
          ),
        }}>
        {text}
      </ReactMarkdown>
    </div>
  );
}

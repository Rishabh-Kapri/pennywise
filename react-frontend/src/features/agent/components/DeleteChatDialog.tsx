import { Button } from '@/components/common';
import styles from './DeleteChatDialog.module.css';

interface DeleteChatDialogProps {
  title: string;
  isDeleting: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}

export function DeleteChatDialog({ title, isDeleting, onCancel, onConfirm }: DeleteChatDialogProps) {
  return (
    <div className={styles.confirmOverlay} role="presentation">
      <div className={styles.confirmDialog} role="dialog" aria-modal="true" aria-labelledby="delete-agent-chat-title">
        <h3 id="delete-agent-chat-title">Delete chat?</h3>
        <p>This will remove "{title.trim() || 'this chat'}" from your chat history.</p>
        <div className={styles.confirmActions}>
          <Button variant="secondary" size="sm" disabled={isDeleting} onClick={onCancel}>
            Cancel
          </Button>
          <Button variant="danger" size="sm" disabled={isDeleting} onClick={onConfirm}>
            {isDeleting ? 'Deleting...' : 'Delete'}
          </Button>
        </div>
      </div>
    </div>
  );
}

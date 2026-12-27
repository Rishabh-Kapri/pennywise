import { Envelope as Mail, Warning } from '@phosphor-icons/react';
import { useState } from 'react';
import { useAppDispatch } from '@/app/hooks';
import { logout } from '@/features/auth/store/authSlice';
import { Modal } from '@/components/common/Modal/Modal';
import { apiClient } from '@/utils';
import { useAccountProfile, type ConnectedProvider } from '@/features/auth/hooks/useAccountProfile';
import { Button } from '@/components/common';
import card from './Card.module.css';
import styles from './GeneralSettings.module.css';

/** One sign-in has a row per app (web, Android) with the same provider ID. */
function uniqueProviders(providers: ConnectedProvider[] = []): ConnectedProvider[] {
  const byId = new Map(providers.map((provider) => [`${provider.providerType}-${provider.providerId}`, provider]));
  return [...byId.values()];
}

export function GeneralSettings() {
  const user = useAccountProfile();
  const providers = uniqueProviders(user?.providers);
  const dispatch = useAppDispatch();
  const [isDeleteModalOpen, setIsDeleteModalOpen] = useState(false);
  const [confirmEmail, setConfirmEmail] = useState('');
  const [isDeleting, setIsDeleting] = useState(false);
  const [deleteError, setDeleteError] = useState<string | null>(null);

  const handleDeleteAccount = async (e: React.FormEvent) => {
    e.preventDefault();
    if (confirmEmail !== user?.email) {
      return;
    }

    setIsDeleting(true);
    setDeleteError(null);
    try {
      await apiClient.delete('auth/users/me', undefined, { email: confirmEmail.trim() });
      await dispatch(logout()).unwrap();
    } catch (err: unknown) {
      console.error('Failed to delete account:', err);
      const errorMessage =
        err instanceof Error ? err.message : 'Failed to delete account. Please try again.';
      setDeleteError(errorMessage);
      setIsDeleting(false);
    }
  };

  const closeDeleteModal = () => {
    setIsDeleteModalOpen(false);
    setConfirmEmail('');
    setDeleteError(null);
  };

  return (
    <>
      <div className={card.card}>
        <div className={styles.cardHeader}>
          <h2>Connected providers</h2>
          <span>{providers.length} connected</span>
        </div>

        {providers.length ? (
          <div className={styles.providerList}>
            {providers.map((provider) => (
              <article key={`${provider.providerType}-${provider.providerId}`} className={styles.providerCard}>
                {provider.picture ? (
                  <img src={provider.picture} alt="" className={styles.providerImage} />
                ) : (
                  <div className={styles.providerFallback}>
                    <Mail size={18} strokeWidth={1.8} />
                  </div>
                )}
                <div className={styles.providerInfo}>
                  <strong>{provider.providerType}</strong>
                  <span>{provider.email || provider.name || provider.providerId}</span>
                </div>
              </article>
            ))}
          </div>
        ) : (
          <p className={styles.empty}>No connected providers found.</p>
        )}
      </div>

      <div className={`${card.card} ${styles.dangerZone}`}>
        <div className={styles.cardHeader}>
          <h2>Danger Zone</h2>
        </div>
        <div className={styles.dangerContent}>
          <div className={styles.dangerInfo}>
            <strong>Delete account</strong>
            <span>Permanently delete your account and all associated budgets, transactions, and data. This action cannot be undone.</span>
          </div>
          <Button variant="dangerGhost" className={styles.deleteButton} onClick={() => setIsDeleteModalOpen(true)}>
            Delete Account
          </Button>
        </div>
      </div>

      <Modal isOpen={isDeleteModalOpen} onClose={closeDeleteModal}>
        <form onSubmit={handleDeleteAccount} className={styles.deleteForm}>
          <div className={styles.modalHeader}>
            <Warning size={24} className={styles.warningIcon} weight="fill" />
            <h3>Delete Account</h3>
          </div>
          
          <div className={styles.modalDescription}>
            <p>This action is <strong>permanent</strong> and <strong>cannot be undone</strong>.</p>
            <p>Budgets you own will be deleted for everyone. You will lose access to budgets others shared with you. Their financial history will stay intact.</p>
          </div>

          <div className={styles.confirmPrompt}>
            <label htmlFor="confirm-email-input">
              Please type your email <strong>{user?.email}</strong> to confirm:
            </label>
            <input
              id="confirm-email-input"
              type="email"
              required
              placeholder={user?.email}
              value={confirmEmail}
              disabled={isDeleting}
              onChange={(e) => setConfirmEmail(e.target.value)}
              className={styles.confirmInput}
            />
          </div>

          {deleteError && (
            <div className={styles.errorMessage}>
              {deleteError}
            </div>
          )}

          <div className={styles.modalActions}>
            <Button variant="secondary" onClick={closeDeleteModal} disabled={isDeleting}>
              Cancel
            </Button>
            <Button variant="danger" type="submit" disabled={isDeleting || confirmEmail !== user?.email}>
              {isDeleting ? 'Deleting...' : 'Permanently Delete'}
            </Button>
          </div>
        </form>
      </Modal>
    </>
  );
}

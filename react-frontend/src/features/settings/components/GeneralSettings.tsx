import { CheckCircle, GoogleLogo, Key, Trash, UserCircle, Warning } from '@phosphor-icons/react';
import { useState } from 'react';
import { useAppDispatch } from '@/app/hooks';
import { logout } from '@/features/auth/store/authSlice';
import { Modal } from '@/components/common/Modal/Modal';
import { apiClient } from '@/utils';
import { useAccountProfile, type ConnectedProvider } from '@/features/auth/hooks/useAccountProfile';
import { Button, Input, Pill } from '@/components/common';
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

  if (user === undefined) return <p role="status">Loading profile…</p>;
  if (!user) return <p role="alert">Couldn’t load your profile. Reopen General to try again.</p>;

  return (
    <>
      <section className={styles.group}>
        <h3><UserCircle size={20} aria-hidden="true" />Profile</h3>
        <div className={card.card}>
          <div className={styles.row}>
            {user.picture ? (
              <img src={user.picture} alt="" className={styles.avatar} />
            ) : (
              <span className={styles.avatar} aria-hidden="true">{(user.name || user.email).slice(0, 1).toUpperCase()}</span>
            )}
            <div className={styles.info}>
              <strong>{user.name || user.email}</strong>
              {user.name && <span>{user.email}</span>}
            </div>
          </div>
        </div>
      </section>

      <section className={styles.group}>
        <h3><Key size={20} aria-hidden="true" />Connected providers</h3>
        <div className={card.card}>
          {providers.map((provider) => (
            <div key={`${provider.providerType}-${provider.providerId}`} className={styles.row}>
              {provider.providerType.toLowerCase() === 'google' ? (
                <GoogleLogo size={24} weight="bold" aria-hidden="true" />
              ) : (
                <Key size={24} aria-hidden="true" />
              )}
              <div className={styles.info}>
                <strong className={styles.provider}>{provider.providerType}</strong>
                <span>{provider.email || provider.name || provider.providerId}</span>
              </div>
              <Pill tone="success"><CheckCircle size={15} weight="fill" aria-hidden="true" />Connected</Pill>
            </div>
          ))}
          {!providers.length && <p>No connected providers found.</p>}
        </div>
      </section>

      <section className={styles.group}>
        <h3><Warning size={20} aria-hidden="true" />Danger zone</h3>
        <div className={`${card.card} ${styles.dangerContent}`}>
          <p>Permanently delete your account and all associated budgets, transactions, and data. This action cannot be undone.</p>
          <Button variant="dangerGhost" onClick={() => setIsDeleteModalOpen(true)}>
            <Trash size={18} aria-hidden="true" />Delete account
          </Button>
        </div>
      </section>

      <Modal isOpen={isDeleteModalOpen} onClose={closeDeleteModal}>
        <form onSubmit={handleDeleteAccount} className={styles.deleteForm}>
          <div className={styles.modalHeader}>
            <Warning size={24} className={styles.warningIcon} weight="fill" />
            <h3>Delete account</h3>
          </div>

          <div className={styles.modalDescription}>
            <p>This action is <strong>permanent</strong> and <strong>cannot be undone</strong>.</p>
            <p>Budgets you own will be deleted for everyone. You will lose access to budgets others shared with you. Their financial history will stay intact.</p>
          </div>

          <div className={styles.confirmPrompt}>
            <label htmlFor="confirm-email-input">
              Please type your email <strong>{user?.email}</strong> to confirm:
            </label>
            <Input
              id="confirm-email-input"
              type="email"
              required
              placeholder={user?.email}
              value={confirmEmail}
              disabled={isDeleting}
              onChange={(e) => setConfirmEmail(e.target.value)}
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
              {isDeleting ? 'Deleting...' : 'Permanently delete'}
            </Button>
          </div>
        </form>
      </Modal>
    </>
  );
}

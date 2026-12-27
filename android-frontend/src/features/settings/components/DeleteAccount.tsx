import { useState } from 'react';
import { StyleSheet, View } from 'react-native';
import { TriangleAlert } from 'lucide-react-native';
import { useAppDispatch, useAppSelector } from '../../../app/hooks';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { ErrorNote, TextField } from '../../../components/Form';
import { Sheet } from '../../../components/Sheet';
import { colors, spacing } from '../../../theme';
import { apiClient } from '../../../utils/api';
import { errorMessage } from '../../../utils/errors';
import { logout } from '../../auth/store/authSlice';

/** Danger Zone: deletes the account and everything in it, after the user types their email. */
export function DeleteAccount() {
  const dispatch = useAppDispatch();
  const email = useAppSelector((state) => state.auth.user?.email);
  const [open, setOpen] = useState(false);
  const [confirmEmail, setConfirmEmail] = useState('');
  const [deleting, setDeleting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const matches = Boolean(email) && confirmEmail.trim().toLowerCase() === email?.toLowerCase();

  const close = () => {
    if (deleting) return;
    setOpen(false);
    setConfirmEmail('');
    setError(null);
  };

  const remove = async () => {
    if (!matches) return;
    setDeleting(true);
    setError(null);
    try {
      await apiClient.delete('auth/users/me', undefined, { email: confirmEmail.trim() });
      await dispatch(logout());
    } catch (err) {
      setError(errorMessage(err, "Couldn't delete your account. Please try again."));
      setDeleting(false);
    }
  };

  return (
    <>
      <Card style={styles.card}>
        <View style={styles.text}>
          <AppText weight="medium" tone="danger">
            Delete account
          </AppText>
          <AppText variant="caption" muted>
            Permanently delete your account and all its budgets, transactions and data. This can't be undone.
          </AppText>
        </View>
        <Button variant="danger" size="sm" onPress={() => setOpen(true)}>
          Delete account
        </Button>
      </Card>

      <Sheet
        visible={open}
        title="Delete account"
        onClose={close}
        headerRight={<TriangleAlert size={20} color={colors.danger} />}
        footer={
          <Button variant="danger" disabled={deleting || !matches} onPress={() => void remove()}>
            {deleting ? 'Deleting…' : 'Permanently delete'}
          </Button>
        }
      >
        <View style={styles.sheetBody}>
          <AppText variant="caption" muted>
            Budgets you own will be deleted for everyone. You will lose access to budgets others shared with you. Their financial history will stay intact.
          </AppText>
          <TextField
            label={`Type ${email ?? 'your email'} to confirm`}
            value={confirmEmail}
            onChangeText={setConfirmEmail}
            placeholder={email}
            keyboardType="email-address"
            autoCapitalize="none"
            autoCorrect={false}
            editable={!deleting}
          />
          {error ? <ErrorNote>{error}</ErrorNote> : null}
        </View>
      </Sheet>
    </>
  );
}

const styles = StyleSheet.create({
  card: {
    gap: spacing.md
  },
  text: {
    gap: 2
  },
  sheetBody: {
    gap: spacing.md,
    paddingBottom: spacing.sm
  }
});

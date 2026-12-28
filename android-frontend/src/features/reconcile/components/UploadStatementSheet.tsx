import { useMemo, useState } from 'react';
import { ActivityIndicator, Alert, StyleSheet, TextInput, ToastAndroid, View } from 'react-native';
import { layout } from '../../../components/layout';
import { AppText } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { PickerField, PickerModal, type PickerOption } from '../../../components/Picker';
import { Sheet } from '../../../components/Sheet';
import { colors, radii, spacing } from '../../../theme';
import { useStatementList, type PickedPdf } from '../statementApi';
import type { Account } from '../../accounts/types';

/** Asks which account the picked files are for and the PDF password, then uploads them. */
export function UploadStatementSheet({
  files,
  accounts,
  initialAccountId,
  upload,
  onClose
}: {
  files: PickedPdf[];
  accounts: Account[];
  initialAccountId: string;
  upload: ReturnType<typeof useStatementList>['upload'];
  onClose: () => void;
}) {
  const [accountId, setAccountId] = useState(initialAccountId);
  const [password, setPassword] = useState('');
  const [pickingAccount, setPickingAccount] = useState(false);
  const [uploading, setUploading] = useState(false);

  const accountOptions: PickerOption[] = useMemo(
    () =>
      accounts
        .filter((a) => a.id && !a.closed && !a.deleted)
        .map((a) => ({ id: a.id as string, label: a.name, sublabel: a.suffix ? `••${a.suffix}` : undefined })),
    [accounts]
  );

  const close = () => {
    onClose();
    setPassword('');
    setAccountId(initialAccountId);
  };

  const submit = async () => {
    setUploading(true);
    try {
      const outcomes = await upload(files, accountId, password);
      const failed = outcomes.filter((o) => !o.ok);
      if (failed.length) {
        Alert.alert(
          failed.length === outcomes.length ? 'Upload failed' : 'Some uploads failed',
          failed.map((o) => `${o.fileName}: ${o.message ?? 'failed'}`).join('\n')
        );
      } else {
        ToastAndroid.show(
          outcomes.length === 1 ? 'Statement uploaded. Reading it now.' : `${outcomes.length} statements uploaded`,
          ToastAndroid.SHORT
        );
      }
      close();
    } finally {
      setUploading(false);
    }
  };

  return (
    <>
      <Sheet
        visible={files.length > 0}
        title={files.length === 1 ? 'Upload statement' : `Upload ${files.length} statements`}
        subtitle={files.map((f) => f.name).join(', ')}
        onClose={close}
        footer={
          <Button disabled={uploading} onPress={() => void submit()}>
            {uploading ? <ActivityIndicator color={colors.onPrimary} /> : 'Upload'}
          </Button>
        }
      >
        <View style={styles.form}>
          <PickerField
            label="Account"
            value={accountOptions.find((o) => o.id === accountId)?.label}
            placeholder="I'll choose later"
            onPress={() => setPickingAccount(true)}
          />
          <View style={layout.gapXs}>
            <AppText variant="label" tone="faint">
              PDF password
            </AppText>
            <TextInput
              value={password}
              onChangeText={setPassword}
              secureTextEntry
              autoCapitalize="none"
              autoCorrect={false}
              placeholder="Only if it's locked"
              placeholderTextColor={colors.faint}
              style={styles.input}
            />
          </View>
        </View>
      </Sheet>

      <PickerModal
        visible={pickingAccount}
        title="Account"
        options={accountOptions}
        selectedId={accountId || null}
        searchPlaceholder="Search accounts"
        clearLabel="I'll choose later"
        onSelect={(id) => {
          setAccountId(id ?? '');
          setPickingAccount(false);
        }}
        onClose={() => setPickingAccount(false)}
      />
    </>
  );
}

const styles = StyleSheet.create({
  form: { gap: spacing.lg, paddingBottom: spacing.md },
  input: {
    minHeight: 48,
    paddingHorizontal: spacing.md,
    borderRadius: radii.md,
    backgroundColor: colors.surfaceStrong,
    color: colors.text,
    fontSize: 15
  }
});

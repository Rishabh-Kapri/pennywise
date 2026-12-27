import { useEffect, useRef, useState } from 'react';
import { Modal, Pressable, StyleSheet, View } from 'react-native';
import AsyncStorage from '@react-native-async-storage/async-storage';
import * as DocumentPicker from 'expo-document-picker';
import * as ImagePicker from 'expo-image-picker';
import { FileText, Images, ScanLine } from 'lucide-react-native';
import DocumentScanner from 'react-native-document-scanner-plugin';
import { useAppSelector } from '../../../app/hooks';
import { AppText } from '../../../components/AppText';
import { PickerOverlay } from '../../../components/Picker';
import { SheetOverlay } from '../../../components/Sheet';
import { colors, radii, spacing } from '../../../theme';
import { LAST_BILL_ACCOUNT_KEY } from '../../../utils/storage';
import type { Account } from '../../accounts/types';
import { FormRow } from '../../jobs/components/ReviewParts';
import { MAX_BILL_PAGES } from '../bill';
import type { BillPage } from '../hooks/useBills';

/** The accounts a bill can be paid from: ones whose money is budgeted. */
export const paidFrom = (accounts: Account[]) =>
  accounts.filter((a) => a.id && !a.deleted && !a.closed && ['savings', 'checking', 'creditCard'].includes(a.type));

const scan = async (): Promise<BillPage[]> => {
  const { scannedImages } = await DocumentScanner.scanDocument({ maxNumDocuments: MAX_BILL_PAGES });
  return (scannedImages ?? []).map((uri, index) => ({ uri, name: `page-${index + 1}.jpg`, type: 'image/jpeg' }));
};

const photos = async (): Promise<BillPage[]> => {
  // a quality below 1 also turns HEIC photos into JPEGs
  const result = await ImagePicker.launchImageLibraryAsync({
    quality: 0.8, allowsMultipleSelection: true, orderedSelection: true, selectionLimit: MAX_BILL_PAGES
  });
  return (result.assets ?? []).map((asset, index) => ({
    uri: asset.uri, name: asset.fileName ?? `page-${index + 1}.jpg`, type: asset.mimeType ?? 'image/jpeg'
  }));
};

const pdf = async (): Promise<BillPage[]> => {
  const result = await DocumentPicker.getDocumentAsync({ type: 'application/pdf', copyToCacheDirectory: true });
  return (result.assets ?? []).map((asset) => ({ uri: asset.uri, name: asset.name, type: asset.mimeType ?? 'application/pdf' }));
};

const WAYS = [
  { label: 'Scan', Icon: ScanLine, pick: scan, failed: "Scanning isn't available in this version of the app." },
  { label: 'Photos', Icon: Images, pick: photos, failed: "Couldn't open your photos." },
  { label: 'PDF', Icon: FileText, pick: pdf, failed: "Couldn't open that file." }
];

/**
 * Scans or picks a bill and the account it was paid from. A new `scanRequest`
 * (from the widget) starts the scanner by itself, once the account is known.
 */
export function AddBillSheet({
  scanRequest = 0,
  onAdd,
  onClose
}: {
  scanRequest?: number;
  onAdd: (accountId: string, pages: BillPage[]) => Promise<boolean>;
  onClose: () => void;
}) {
  const accounts = paidFrom(useAppSelector((state) => state.accounts.allAccounts));
  const [accountId, setAccountId] = useState<string | null>(null);
  const [choosing, setChoosing] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const account = accounts.find((a) => a.id === accountId);
  const scanned = useRef(0);

  useEffect(() => {
    void AsyncStorage.getItem(LAST_BILL_ACCOUNT_KEY).then((last) => {
      setAccountId((current) => current ?? last);
      if (scanned.current !== scanRequest && !last) setChoosing(true);
    });
    // only when the sheet opens
  }, []);

  const add = async ({ pick, failed }: (typeof WAYS)[number]) => {
    if (!account?.id) {
      setError('Choose the account you paid from first.');
      return;
    }
    setError(null);
    let pages: BillPage[];
    try {
      pages = await pick();
    } catch {
      setError(failed);
      return;
    }
    if (!pages.length) return;
    setBusy(true);
    void AsyncStorage.setItem(LAST_BILL_ACCOUNT_KEY, account.id);
    if (await onAdd(account.id, pages)) onClose();
    else setBusy(false);
  };

  const canScan = Boolean(account?.id) && !choosing && !busy;
  useEffect(() => {
    if (!canScan || scanned.current === scanRequest) return;
    scanned.current = scanRequest;
    void add(WAYS[0]);
  }, [canScan, scanRequest]);

  return (
    <Modal
      visible
      transparent
      statusBarTranslucent
      navigationBarTranslucent
      animationType="slide"
      onRequestClose={() => (choosing ? setChoosing(false) : onClose())}
    >
      <SheetOverlay title="Add a bill" onClose={onClose}>
        <View style={styles.body}>
          <AppText variant="caption" muted>
            Pennywise reads it and adds the transaction, or attaches it to the payment if you already have it.
          </AppText>
          <FormRow label="Paid from" value={account?.name} divider={false} onPress={() => setChoosing(true)} />
          <View style={styles.ways}>
            {WAYS.map((way) => (
              <Pressable
                key={way.label}
                accessibilityRole="button"
                disabled={busy}
                style={({ pressed }) => [styles.way, (pressed || busy) && styles.dim]}
                onPress={() => void add(way)}
              >
                <way.Icon size={22} color={colors.text} />
                <AppText weight="medium">{way.label}</AppText>
              </Pressable>
            ))}
          </View>
          {busy ? <AppText variant="caption" muted>Uploading…</AppText> : null}
          {error ? <AppText variant="caption" tone="danger">{error}</AppText> : null}
        </View>
      </SheetOverlay>
      {choosing ? (
        <PickerOverlay
          title="Paid from"
          options={accounts.map((a) => ({ id: a.id as string, label: a.name }))}
          selectedId={accountId}
          onSelect={(id) => {
            setAccountId(id);
            setError(null);
            setChoosing(false);
          }}
          onClose={() => setChoosing(false)}
        />
      ) : null}
    </Modal>
  );
}

const styles = StyleSheet.create({
  body: { gap: spacing.md, paddingBottom: spacing.sm },
  ways: { flexDirection: 'row', gap: spacing.sm },
  way: {
    flex: 1,
    alignItems: 'center',
    justifyContent: 'center',
    gap: spacing.sm,
    minHeight: 84,
    borderRadius: radii.lg,
    backgroundColor: colors.surfaceStrong
  },
  dim: { opacity: 0.5 }
});

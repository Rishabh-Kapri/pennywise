import { useEffect, useRef, useState } from 'react';
import { Modal, Pressable, StyleSheet, View } from 'react-native';
import AsyncStorage from '@react-native-async-storage/async-storage';
import { FileText, Images, ScanLine } from 'lucide-react-native';
import { useAppSelector } from '../../../app/hooks';
import { layout } from '../../../components/layout';
import { AppText, Caption } from '../../../components/AppText';
import { PickerOverlay } from '../../../components/Picker';
import { SheetOverlay } from '../../../components/Sheet';
import { colors, radii, spacing } from '../../../theme';
import { LAST_BILL_ACCOUNT_KEY } from '../../../utils/storage';
import type { Account } from '../../accounts/types';
import type { PickedFile } from '../../documents/pickFiles';
import { FormRow } from '../../jobs/components/ReviewParts';
import { pickBillPdf, pickBillPhotos, scanBill } from '../pickBill';

/** The accounts a bill can be paid from: ones whose money is budgeted. */
export const paidFrom = (accounts: Account[]) =>
  accounts.filter((a) => a.id && !a.deleted && !a.closed && ['savings', 'checking', 'creditCard'].includes(a.type));

const WAYS = [
  { label: 'Scan', Icon: ScanLine, pick: scanBill, failed: "Scanning isn't available in this version of the app." },
  { label: 'Photos', Icon: Images, pick: pickBillPhotos, failed: "Couldn't open your photos." },
  { label: 'PDF', Icon: FileText, pick: pickBillPdf, failed: "Couldn't open that file." }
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
  onAdd: (accountId: string, pages: PickedFile[]) => Promise<boolean>;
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
    let pages: PickedFile[];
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
          <Caption>
            Pennywise reads it and adds the transaction, or attaches it to the payment if you already have it.
          </Caption>
          <FormRow label="Paid from" value={account?.name} divider={false} onPress={() => setChoosing(true)} />
          <View style={layout.columns}>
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
          {busy ? <Caption>Uploading…</Caption> : null}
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

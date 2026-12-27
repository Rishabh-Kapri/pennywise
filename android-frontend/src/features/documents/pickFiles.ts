import { Alert } from 'react-native';
import * as DocumentPicker from 'expo-document-picker';
import * as ImagePicker from 'expo-image-picker';
import DocumentScanner from 'react-native-document-scanner-plugin';

export type PickedFile = { uri: string; name: string; type: string };

/** keep in step with service.MaxScanPages on the API */
const MAX_SCAN_PAGES = 20;

/** Alert-based yes/no, so the capture loop can await the user's choice. */
function confirmAsync(title: string, message: string, confirmLabel: string): Promise<boolean> {
  return new Promise((resolve) => {
    Alert.alert(
      title,
      message,
      [
        { text: 'Done', style: 'cancel', onPress: () => resolve(false) },
        { text: confirmLabel, onPress: () => resolve(true) }
      ],
      { cancelable: true, onDismiss: () => resolve(false) }
    );
  });
}

function assetToFile(
  asset: { uri: string; fileName?: string | null; mimeType?: string | null },
  index: number
): PickedFile {
  return {
    uri: asset.uri,
    name: asset.fileName ?? `receipt-${Date.now()}-${index + 1}.jpg`,
    type: asset.mimeType ?? 'image/jpeg'
  };
}

/** Opens the document scanner; the cleaned-up pages, or none when the user backs out. */
export async function scanPages(): Promise<string[]> {
  const { scannedImages } = await DocumentScanner.scanDocument({ maxNumDocuments: MAX_SCAN_PAGES });
  return scannedImages ?? [];
}

/**
 * Multi-shot capture: the camera reopens after each frame so a stack of bills
 * can be scanned in one go; the caller uploads the whole batch together.
 */
export async function pickFromCamera(): Promise<PickedFile[]> {
  const { status } = await ImagePicker.requestCameraPermissionsAsync();
  if (status !== 'granted') return [];

  const captured: PickedFile[] = [];
  for (;;) {
    const result = await ImagePicker.launchCameraAsync({ quality: 0.7 });
    const asset = result.assets?.[0];
    if (result.canceled || !asset) break;

    captured.push(assetToFile(asset, captured.length));
    const more = await confirmAsync(
      'Scan another?',
      `${captured.length} ${captured.length === 1 ? 'bill' : 'bills'} captured.`,
      'Scan another'
    );
    if (!more) break;
  }

  return captured;
}

export async function pickFromGallery(): Promise<PickedFile[]> {
  const result = await ImagePicker.launchImageLibraryAsync({
    quality: 0.7,
    allowsMultipleSelection: true,
    selectionLimit: 10
  });
  if (result.canceled) return [];
  return (result.assets ?? []).map(assetToFile);
}

export async function pickDocument(): Promise<PickedFile[]> {
  const result = await DocumentPicker.getDocumentAsync({
    type: ['application/pdf', 'image/*'],
    copyToCacheDirectory: true,
    multiple: true
  });
  if (result.canceled) return [];
  return (result.assets ?? []).map((asset) => ({
    uri: asset.uri,
    name: asset.name,
    type: asset.mimeType ?? 'application/pdf'
  }));
}

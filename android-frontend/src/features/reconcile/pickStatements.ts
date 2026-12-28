import { Alert } from 'react-native';
import * as DocumentPicker from 'expo-document-picker';
import type { PickedPdf } from './statementApi';

const MAX_BYTES = 20 * 1024 * 1024;

/** The PDFs and CSVs the user picked, less any that can't be uploaded. */
export async function pickStatements(): Promise<PickedPdf[]> {
  const result = await DocumentPicker.getDocumentAsync({
    // file managers label a CSV any of these; the name decides
    type: ['application/pdf', 'text/csv', 'text/comma-separated-values', 'text/plain'],
    copyToCacheDirectory: true,
    multiple: true
  });
  if (result.canceled) return [];
  const all = result.assets ?? [];
  const assets = all.filter((a) => /\.(pdf|csv)$/i.test(a.name));
  if (assets.length < all.length) Alert.alert('Only PDFs and CSVs', 'Other files were left out.');
  const tooBig = assets.filter((a) => (a.size ?? 0) > MAX_BYTES);
  if (tooBig.length) Alert.alert('Too large', `${tooBig.map((a) => a.name).join(', ')} is over 20 MB.`);
  return assets
    .filter((a) => (a.size ?? 0) <= MAX_BYTES)
    .map((a) => ({ uri: a.uri, name: a.name, type: /\.csv$/i.test(a.name) ? 'text/csv' : 'application/pdf' }));
}

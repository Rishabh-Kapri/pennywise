import * as DocumentPicker from 'expo-document-picker';
import * as ImagePicker from 'expo-image-picker';
import DocumentScanner from 'react-native-document-scanner-plugin';
import type { PickedFile } from '../documents/pickFiles';
import { MAX_BILL_PAGES } from './bill';

// The pages of one bill, so unlike documents/pickFiles these keep their order,
// stop at what the server reads, and give no pages when the user backs out.

export const scanBill = async (): Promise<PickedFile[]> => {
  const { scannedImages } = await DocumentScanner.scanDocument({ maxNumDocuments: MAX_BILL_PAGES });
  return (scannedImages ?? []).map((uri, index) => ({ uri, name: `page-${index + 1}.jpg`, type: 'image/jpeg' }));
};

export const pickBillPhotos = async (): Promise<PickedFile[]> => {
  // a quality below 1 also turns HEIC photos into JPEGs
  const result = await ImagePicker.launchImageLibraryAsync({
    quality: 0.8, allowsMultipleSelection: true, orderedSelection: true, selectionLimit: MAX_BILL_PAGES
  });
  return (result.assets ?? []).map((asset, index) => ({
    uri: asset.uri, name: asset.fileName ?? `page-${index + 1}.jpg`, type: asset.mimeType ?? 'image/jpeg'
  }));
};

export const pickBillPdf = async (): Promise<PickedFile[]> => {
  const result = await DocumentPicker.getDocumentAsync({ type: 'application/pdf', copyToCacheDirectory: true });
  return (result.assets ?? []).map((asset) => ({ uri: asset.uri, name: asset.name, type: asset.mimeType ?? 'application/pdf' }));
};

import { Alert, ToastAndroid } from 'react-native';
import { errorText } from '../../utils/errors';
import { saveDocumentToDevice, type DocumentFileRef } from './documentFile';

/** Saves a document to the phone and tells the user how it went. */
export async function downloadDocument(doc: DocumentFileRef) {
  try {
    const result = await saveDocumentToDevice(doc);
    if (result.status === 'saved') {
      ToastAndroid.show(`Saved ${result.fileName}`, ToastAndroid.SHORT);
    }
  } catch (err: unknown) {
    Alert.alert('Download failed', errorText(err, 'Could not save this document.'));
  }
}

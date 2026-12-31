import * as FileSystem from 'expo-file-system/legacy';
import { apiClient } from '../../utils/api';

/**
 * Viewing and saving a document are deliberately different operations.
 *
 * **Viewing** pulls the body into the app's own cache directory and renders it
 * from there. The cache is private to the app, is evicted by Android under
 * storage pressure, and never appears in the gallery or Downloads — so opening
 * a receipt to look at it does not leave a copy on the device.
 *
 * **Saving** is the explicit user action: it copies that same body out to a
 * folder the user picks through the Storage Access Framework, which is the only
 * way to write outside the sandbox without a legacy storage permission.
 */

/** Extension carried by the stored file name, defaulted per mime type. */
function extensionFor(fileName: string, mimeType: string): string {
  const dot = fileName.lastIndexOf('.');
  if (dot > 0 && dot < fileName.length - 1) {
    return fileName.slice(dot);
  }
  if (mimeType === 'application/pdf') return '.pdf';
  if (mimeType === 'text/plain') return '.txt';
  if (mimeType === 'image/png') return '.png';
  if (mimeType === 'image/webp') return '.webp';
  if (mimeType === 'image/heic') return '.heic';
  return '.jpg';
}

function baseName(fileName: string): string {
  const dot = fileName.lastIndexOf('.');
  return dot > 0 ? fileName.slice(0, dot) : fileName;
}

export interface DocumentFileRef {
  id: string;
  fileName: string;
  mimeType: string;
  sizeBytes?: number;
  /** API path of the body; defaults to the document library's. A statement's
   * PDF lives at statements/:id/file. */
  contentPath?: string;
  /** Download again even when a copy is cached: for a file the server draws
   * on request (a statement's rebuilt PDF), which can change between views. */
  fresh?: boolean;
}

/** Cache path a document's body is read from; shared across every screen. */
export function documentCacheUri(doc: DocumentFileRef): string {
  const prefix = doc.contentPath ? 'file' : 'receipt';
  // Earlier versions wrote HTTP error bodies directly to receipt-<id>.
  return `${FileSystem.cacheDirectory}v2-${apiClient.documentScope}-${prefix}-${doc.id}${extensionFor(doc.fileName, doc.mimeType)}`;
}

let sequence = 0;

async function hasBody(uri: string, expected?: number) {
  const info = await FileSystem.getInfoAsync(uri);
  return info.exists && info.size > 0 && (!expected || info.size === expected);
}

/** Expo on Android writes the response body even on a 401. Only publish a
 * complete download, keeping concurrent thumbnail and viewer attempts separate. */
export async function ensureDocumentCached(doc: DocumentFileRef): Promise<string> {
  const visit = apiClient.scope?.budget;
  const target = documentCacheUri(doc);
  // Reauthorize PDF originals, emails and statements on every view and save.
  if (!doc.contentPath && doc.mimeType !== 'application/pdf' && doc.mimeType !== 'text/plain' && !doc.fresh && await hasBody(target, doc.sizeBytes)) {
    return target;
  }
  if (apiClient.scope?.budget !== visit) throw new Error('Budget changed');

  const staging = `${target}.${Date.now()}-${++sequence}.part`;
  try {
    const result = await apiClient.download(doc.contentPath ?? `documents/${doc.id}/content`, (url, headers) =>
      FileSystem.downloadAsync(url, staging, { headers })
    );
    if (result.status !== 200) throw new Error(`Could not load this document (HTTP ${result.status})`);
    if (!(await hasBody(staging, doc.sizeBytes))) throw new Error('The document download was incomplete.');
    if (apiClient.scope?.budget !== visit) throw new Error('Budget changed');
    await FileSystem.moveAsync({ from: staging, to: target });
    return target;
  } catch (error) {
    await FileSystem.deleteAsync(staging, { idempotent: true }).catch(() => undefined);
    throw error;
  }
}

export type SaveResult =
  | { status: 'saved'; fileName: string }
  | { status: 'cancelled' };

/**
 * Copies the document into a user-chosen folder via the Storage Access
 * Framework. Android returns no path for a SAF document, only an opaque URI,
 * so the caller can confirm the file name but not where it landed.
 */
export async function saveDocumentToDevice(doc: DocumentFileRef): Promise<SaveResult> {
  const cached = await ensureDocumentCached({ ...doc, fresh: false });

  const permission = await FileSystem.StorageAccessFramework.requestDirectoryPermissionsAsync();
  if (!permission.granted) {
    return { status: 'cancelled' };
  }

  const body = await FileSystem.readAsStringAsync(cached, {
    encoding: FileSystem.EncodingType.Base64
  });

  // SAF appends the extension implied by the mime type, so hand it the stem
  // only or the saved file ends up as "receipt.pdf.pdf".
  const target = await FileSystem.StorageAccessFramework.createFileAsync(
    permission.directoryUri,
    baseName(doc.fileName),
    doc.mimeType
  );
  await FileSystem.writeAsStringAsync(target, body, {
    encoding: FileSystem.EncodingType.Base64
  });

  return { status: 'saved', fileName: doc.fileName };
}

import SmsReceiver from '../../../modules/sms-receiver';
import { importable, type InboxSms } from './smsImport';
import { ensureReadSmsPermission } from './smsPermission';

/** The most messages read from the inbox at once, personal ones included. */
export const SMS_READ_LIMIT = 3000;

export type Inbox = { denied: true } | { denied: false; messages: InboxSms[]; /** Older ones were left out. */ cut: boolean };

/** Reads the last `days` days of the inbox. Nothing leaves the phone. */
export async function readInbox(days: number): Promise<Inbox> {
  if (!SmsReceiver) throw new Error('This version of the app can’t read messages. Install the latest APK.');
  if (!(await ensureReadSmsPermission())) return { denied: true };
  const read = await SmsReceiver.getInboxMessages(Date.now() - days * 24 * 60 * 60 * 1000, SMS_READ_LIMIT);
  return { denied: false, messages: importable(read), cut: read.length >= SMS_READ_LIMIT };
}

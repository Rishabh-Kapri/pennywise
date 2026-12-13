/**
 * The banks the web has logos for (react-frontend/src/features/accounts/bankLogos.ts).
 * An account stores its bank's id in `account.bank`; older accounts have none,
 * so the bank is read off the name. The app draws a monogram in the bank's
 * colour instead of the web's SVG logos.
 */
export interface BankBrand {
  id: string;
  name: string;
  /** What people call it; seeds the account name ("HDFC Checking"). */
  short: string;
  color: string;
}

const BANKS: Array<BankBrand & { match: RegExp }> = [
  { id: 'hdfc', short: 'HDFC', name: 'HDFC Bank', color: '#1F4E9A', match: /\bhdfc\b/i },
  { id: 'icici', short: 'ICICI', name: 'ICICI Bank', color: '#B02A30', match: /\bicici\b/i },
  { id: 'sbi', short: 'SBI', name: 'State Bank of India', color: '#2A93D5', match: /\b(sbi|state bank)\b/i },
  { id: 'axis', short: 'Axis', name: 'Axis Bank', color: '#97144D', match: /\baxis\b/i },
  { id: 'kotak', short: 'Kotak', name: 'Kotak Mahindra Bank', color: '#E2231A', match: /\bkotak\b/i },
  { id: 'pnb', short: 'PNB', name: 'Punjab National Bank', color: '#A3123A', match: /\b(pnb|punjab national)\b/i },
  { id: 'canara', short: 'Canara', name: 'Canara Bank', color: '#0091D5', match: /\bcanara\b/i }
];

export const BANK_BRANDS: BankBrand[] = BANKS.map(({ id, name, short, color }) => ({ id, name, short, color }));

/** The account's bank: its stored id if it has one, else guessed from its name. */
export function getBankBrand(accountName?: string | null, bankId?: string | null): BankBrand | null {
  if (bankId) {
    const stored = BANK_BRANDS.find((bank) => bank.id === bankId);
    if (stored) return stored;
  }
  if (!accountName) return null;
  return BANKS.find((bank) => bank.match.test(accountName)) ?? null;
}

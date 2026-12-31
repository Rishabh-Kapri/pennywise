/** Clearing old jobs: its choices and what it says about itself. */

export const KEEP_CHOICES = [
  { value: '30', label: '30 days' },
  { value: '60', label: '60 days' },
  { value: '90', label: '90 days' },
  { value: '180', label: '6 months' },
  { value: '365', label: '1 year' },
] as const;

export const EVERY_CHOICES = [
  { value: '12h', label: 'Every 12 hours' },
  { value: 'day', label: 'Once a day' },
  { value: 'week', label: 'Once a week' },
] as const;

export const CLEANUP_INTRO =
  'Finished jobs keep a copy of each email and text message. This removes those copies once they are old. Transactions, bills, statements and receipts stay, and nothing is imported twice.';

export const CLEANUP_WARNING =
  "A cleared message can't be run again, and one that never became a transaction can't be read here any more. Failed jobs, messages in Review and emails behind your bills are left alone.";

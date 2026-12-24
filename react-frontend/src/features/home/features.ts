/** The words of each feature page. The site's menu, cards and footer list them in this order. */
export interface Feature {
  id: 'capture' | 'penny' | 'follow-up' | 'planning' | 'privacy';
  name: string;
  /** The page's headline and the sentence under it. */
  title: string;
  lead: string;
  /** The heading over the page's working sample. */
  sample: [title: string, lead: string];
  points: [title: string, text: string][];
  details: [title: string, text: string][];
}

export const FEATURES: Feature[] = [
  {
    id: 'capture',
    name: 'Capture',
    title: 'Payments file themselves.',
    lead: 'Cipher reads each bank alert, checks what it read, and adds the transaction to your budget.',
    sample: ['From inbox to budget.', 'Five steps, and you can look at each one.'],
    points: [
      ['It learns your shops', 'Correct a category once and the next payment to that shop lands in the right place.'],
      ['It stops when unsure', 'If the details don’t match the email, the message waits for you with everything it found filled in.'],
      ['It checks the bank’s version', 'Add a statement and every line is matched to your transactions, with the gaps listed.'],
    ],
    details: [
      ['Email alerts', 'Connect Gmail and each alert is read as it arrives. No bank login.'],
      ['Bank SMS', 'The Android app can pick up payments from your bank’s texts.'],
      ['Past emails', 'Bring in older alerts to fill a period you missed. The same message is never added twice.'],
      ['Foreign payments', 'A card alert in dollars is filed at the rupee amount the bank gives.'],
      ['Statements', 'Upload a PDF or the bank’s CSV export, and compare it line by line.'],
      ['When sync stops', 'You’re told, and reports say from which date transactions may be missing.'],
    ],
  },
  {
    id: 'penny',
    name: 'Penny',
    title: 'Ask about your money.',
    lead: 'Penny looks through your budget first, then answers, and shows you where it looked.',
    sample: ['Ask it something.', 'Every answer comes with the steps behind it.'],
    points: [
      ['Reads, never moves', 'Penny can look things up in your budget. It can’t change it.'],
      ['Remembers what you mean', 'Tell it which shops count as medical, and it uses that from then on.'],
      ['Runs on the model you pick', 'Bring a key for OpenAI, Anthropic or OpenRouter, or run Ollama on your own machine.'],
    ],
    details: [
      ['Answers as they’re written', 'Each look-up appears while it runs, and the answer streams in after it.'],
      ['One budget at a time', 'It only sees the budget you have open, and only if you’re a member.'],
      ['Switch models', 'Choose another model from the message box at any point.'],
      ['Pick up where you left off', 'Earlier conversations are kept, so you can go back to one.'],
      ['Your numbers, hidden', 'Account, card and phone numbers are swapped out before the model sees them.'],
      ['Know the cost', 'See what each model and each task has cost you.'],
    ],
  },
  {
    id: 'follow-up',
    name: 'Follow-up',
    title: 'Loose ends get followed.',
    lead: 'Refunds, bills and card payments stay on watch until the money moves.',
    sample: ['It asks, you confirm.', 'A refund is only matched when you say so.'],
    points: [
      ['Refunds', 'Say you expect one. When a likely credit arrives you’re asked, and if it goes quiet you’re told.'],
      ['Bills', 'A bill email and the bank’s debit settle the same bill, so nothing is counted twice.'],
      ['Money you’ve lent', 'Keep track of who owes you, and match part payments as they come.'],
    ],
    details: [
      ['Three days’ notice', 'A bill you pay yourself is announced three days before it’s due.'],
      ['Quiet automatic payments', 'You’re only warned ahead if the account can’t cover one.'],
      ['Not seen, never “unpaid”', 'If a payment is late, Pennywise says it hasn’t seen it. You know best.'],
      ['Silence counts', 'A refund with no date is raised once after 14 days without a sign of it.'],
      ['It takes no for an answer', 'Say “not this one” and that payment isn’t offered again.'],
      ['No AI involved', 'Plain rules do the following up, so none of it is sent to a model.'],
    ],
  },
  {
    id: 'planning',
    name: 'Planning',
    title: 'See the tight week coming.',
    lead: 'Your balances, run forward through everything that’s already due.',
    sample: ['A week’s warning.', 'And the transfer that would fix it.'],
    points: [
      ['Goals', 'An emergency fund, a loan paid off early, a trip. Each suggests monthly targets for you to approve.'],
      ['What if', 'Try a big purchase or a pay change against the next year. Your real budget stays as it is.'],
      ['Month review', 'Compare what you planned with what happened, and cover each category that went below zero.'],
    ],
    details: [
      ['What it counts', 'Open bills, card statements, loan and card EMIs, repeating payments and money owed to you with a date.'],
      ['Safe suggestions', 'A transfer never takes the other account below the minimum you set for it.'],
      ['Idle cash', 'See what your accounts could spare after everything due and set aside.'],
      ['Months ahead', 'Expected income against what each category will ask for.'],
      ['Financial health', 'Savings rate, emergency cover, debt payments and more, each with its trend.'],
      ['Everyday spending', 'Left out unless you switch it on, so a warning only names real payments.'],
    ],
  },
  {
    id: 'privacy',
    name: 'Privacy',
    title: 'You choose who sees what.',
    lead: 'The people in your household, and every AI model you connect.',
    sample: ['Decide what a model sees.', 'Set it for each model, task by task.'],
    points: [
      ['Numbers are swapped out', 'Account, card and phone numbers are replaced before a message leaves, and put back in the answer.'],
      ['Codes never leave', 'One-time codes, CVVs, PINs and passwords are removed from a message, not just hidden.'],
      ['Yours to run', 'Host the whole thing with Docker Compose and use a model on your own machine.'],
    ],
    details: [
      ['Share a budget', 'Invite people to edit, or only to look. The owner’s keys run the AI.'],
      ['Originals stay private', 'Your bank emails and statements are yours until you choose to share them.'],
      ['When someone leaves', 'Their access ends at once, and their mailbox is disconnected from the budget.'],
      ['Who changed what', 'History keeps each change to the budget and lets you undo assignments.'],
      ['Notes stay out', 'Notes on your transactions aren’t sent to a model unless you allow it.'],
      ['Read the code', 'The source is on GitHub, so you can check all of this.'],
    ],
  },
];

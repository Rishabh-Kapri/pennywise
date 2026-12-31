import {
  Ban, Brain, CircleAlert, CircleCheck, CirclePlus, Code, Coins, CopyX, FileText, GraduationCap, Inbox, Landmark, ListChecks,
  LoaderCircle, Lock, Mail, MessageSquareText, ReceiptIndianRupee, ScanSearch, ScanText, ShieldAlert, ShieldCheck, Shapes, Sparkles, Store,
  TriangleAlert, Unplug, type LucideIcon
} from 'lucide-react-native';
import type { IconTile } from '../../components/IconTile';
import type { EmailGroup, JobRun } from './jobTree';
import type { ReasonGroup } from './reviewForm';
import { colors } from '../../theme';

// Every picture the job screens use, so one thing looks the same everywhere.

type Tone = NonNullable<Parameters<typeof IconTile>[0]['tone']>;

export const TONE_COLORS: Record<Tone, string> = {
  primary: colors.primary,
  success: colors.success,
  danger: colors.danger,
  warning: colors.warning,
  neutral: colors.muted
};

/** By the step's label, and by its pipeline id. */
const STEP_ICONS: Record<string, LucideIcon> = {
  Check: ScanSearch,
  Extract: ScanText,
  Verify: ShieldCheck,
  Memory: Brain,
  Predict: Sparkles,
  Create: CirclePlus,
  Learn: GraduationCap,
  Read: ScanText,
  Save: CircleCheck,
  Add: CirclePlus,
  check: ScanSearch,
  extract: ScanText,
  verify: ShieldCheck,
  lookup: Brain,
  predict: Sparkles
};
export const stepIcon = (step: string): LucideIcon => STEP_ICONS[step] ?? ListChecks;

export const SOURCE_ICONS: Record<string, LucideIcon> = { email: Mail, sms: MessageSquareText, api: Code };

export function runIcon(run: JobRun): LucideIcon {
  if (run.kind === 'statement') return FileText;
  if (run.kind === 'receipt') return ReceiptIndianRupee;
  if (run.kind === 'other') return ListChecks;
  return (run.kind === 'message' && SOURCE_ICONS[run.root.source ?? '']) || Mail;
}

export const GROUPS: Record<EmailGroup, { icon: LucideIcon; tone: Tone }> = {
  attention: { icon: TriangleAlert, tone: 'warning' },
  active: { icon: LoaderCircle, tone: 'primary' },
  created: { icon: CircleCheck, tone: 'success' },
  skipped: { icon: Inbox, tone: 'neutral' },
  cancelled: { icon: Ban, tone: 'neutral' }
};

export const REASON_ICONS: Record<ReasonGroup, LucideIcon> = {
  no_category: Shapes,
  predict_off: Store,
  unknown_account: Landmark,
  closed_account: Lock,
  foreign_currency: Coins,
  unverified_sender: ShieldAlert,
  possible_duplicate: CopyX,
  unverified: ShieldAlert,
  unsure: CircleAlert,
  step_failed: Unplug,
  other: Inbox
};

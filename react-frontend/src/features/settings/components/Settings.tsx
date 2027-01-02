import {
  ArrowsClockwise,
  Brain,
  HandCoins,
  Receipt,
  Files,
  Plugs,
  FileMagnifyingGlass,
  GearSix,
  ListChecks,
  MagnifyingGlass,
  Money as Banknote,
  EnvelopeSimple,
  Sparkle,
  Tag,
  TreeStructure,
  UsersThree,
  type IconProps,
} from '@phosphor-icons/react';
import {
  lazy,
  Suspense,
  useEffect,
  useRef,
  useState,
  type ComponentType,
  type KeyboardEvent,
} from 'react';
import { useSearchParams } from 'react-router-dom';
import { useIsMobile } from '@/hooks/useIsMobile';
import { SettingsTitle } from './SettingsTitle';
import { GeneralSettings } from './GeneralSettings';
import { AISettings } from './AISettings';
import { TagSettings } from './TagSettings';
import { MailSettings } from './MailSettings';
import { SharingSettings } from '@/features/sharing/components/SharingSettings';

// heavier, data-driven sections: keep them out of the settings entry chunk
const Recurring = lazy(() => import('@/features/recurring/components/Recurring'));
const PredictionReview = lazy(
  () => import('@/features/predictionReview/components/PredictionReview'),
);
const LoanOverview = lazy(() => import('@/features/loans/components/LoanOverview'));
const UpcomingBills = lazy(() => import('@/features/bills/UpcomingBills'));
const MoneyOwed = lazy(() => import('@/features/owed/MoneyOwed'));
const Jobs = lazy(() => import('@/features/jobs/components/Jobs'));
const ConnectedAgents = lazy(() => import('@/features/connectedAgents/ConnectedAgents'));
const WhatPennywiseLearned = lazy(() => import('@/features/memory/WhatPennywiseLearned'));
const DocumentLibrary = lazy(() => import('@/features/documents/components/DocumentLibrary'));
const StatementReconcile = lazy(() => import('@/features/reconcile/components/StatementReconcile'));
import styles from './Settings.module.css';
import { AppLoader } from '@/components/common/AppLoader/AppLoader';

type GroupId = 'account' | 'budget' | 'automation';

interface SectionDef {
  id: string;
  group: GroupId;
  label: string;
  icon: ComponentType<IconProps>;
  description: string;
  /** Extra words the nav search matches on. */
  keywords?: string;
  /** The section renders its own title, so the page header is left out. */
  ownHeader?: boolean;
  component: ComponentType;
}

const GROUPS: { id: GroupId; label: string }[] = [
  { id: 'account', label: 'Account' },
  { id: 'budget', label: 'Budget' },
  { id: 'automation', label: 'Automation' },
];

const SECTIONS = [
  {
    id: 'general',
    component: GeneralSettings,
    group: 'account',
    label: 'General',
    icon: GearSix,
    description: 'Your profile and the Google account you sign in with.',
    keywords: 'profile google gmail delete account',
  },
  {
    id: 'sharing',
    component: SharingSettings,
    group: 'budget',
    label: 'Sharing',
    icon: UsersThree,
    description: 'Who else can open this budget, and what they can change.',
    keywords: 'share invite partner family member collaborate household access viewer editor leave',
  },
  {
    id: 'loans',
    component: LoanOverview,
    group: 'budget',
    label: 'Loans',
    icon: Banknote,
    description: 'Payoff progress and a payoff simulator for each loan account.',
    keywords: 'emi mortgage debt interest',
  },
  {
    id: 'recurring',
    component: Recurring,
    ownHeader: true,
    group: 'budget',
    label: 'Recurring',
    icon: ArrowsClockwise,
    description: 'Scheduled transactions that are created for you automatically.',
    keywords: 'subscription schedule repeat',
  },
  {
    id: 'bills',
    component: UpcomingBills,
    group: 'budget',
    label: 'Upcoming bills',
    icon: Receipt,
    description: 'Bills from your email and payments you track, until each one is paid.',
    keywords: 'bill due payment autopay reminder upcoming emi rent electricity',
  },
  {
    id: 'owed',
    component: MoneyOwed,
    group: 'budget',
    label: 'Money owed to me',
    icon: HandCoins,
    description: 'Refunds, reimbursements and money you lent, until they arrive.',
    keywords: 'refund reimbursement lent borrow owe expected',
  },
  {
    id: 'documents',
    component: DocumentLibrary,
    ownHeader: true,
    group: 'budget',
    label: 'Documents',
    icon: Files,
    description: 'Every receipt and scan in this budget, and what was read off it.',
    keywords: 'receipt scan attachment read items bought',
  },
  {
    id: 'reconcile',
    component: StatementReconcile,
    ownHeader: true,
    group: 'budget',
    label: 'Reconcile',
    icon: FileMagnifyingGlass,
    description: 'Match bank statement PDFs against your transactions.',
    keywords: 'statement pdf import',
  },
  {
    id: 'tags',
    component: TagSettings,
    ownHeader: true,
    group: 'budget',
    label: 'Tags',
    icon: Tag,
    description: 'Create, rename and recolour transaction tags.',
    keywords: 'label colour color',
  },
  {
    id: 'ai',
    component: AISettings,
    group: 'automation',
    label: 'AI & Predictions',
    icon: Sparkle,
    description: 'Your AI providers, how well predictions are doing, and API keys.',
    keywords: 'openai anthropic openrouter ollama lumo proton model key llm classifier',
  },
  {
    id: 'review',
    component: PredictionReview,
    ownHeader: true,
    group: 'automation',
    label: 'Prediction Review',
    icon: ListChecks,
    description: 'Confirm or correct transactions the AI classified.',
    keywords: 'approve correct classify',
  },
  {
    id: 'memory',
    component: WhatPennywiseLearned,
    group: 'automation',
    label: 'What Pennywise learned',
    icon: Brain,
    description: 'Where it thinks payments and things you buy belong. Correct it, or have it forget.',
    keywords: 'memory remember learn forget merchant payee category habit rule try test scenario embedding model',
  },
  {
    id: 'mail',
    component: MailSettings,
    group: 'automation',
    label: 'Email sync',
    icon: EnvelopeSimple,
    description: 'The Gmail accounts Pennywise reads bank alerts from.',
    keywords: 'gmail mailbox connect inbox permissions',
  },
  {
    id: 'agents',
    component: ConnectedAgents,
    group: 'automation',
    label: 'Connected agents',
    icon: Plugs,
    description: 'Let Claude Code, Codex and other agents read this budget.',
    keywords: 'mcp claude codex agent connect key privacy tool',
  },
  {
    id: 'jobs',
    component: Jobs,
    group: 'automation',
    label: 'Jobs',
    icon: TreeStructure,
    description: 'What happened to each email, and why anything stopped.',
    keywords: 'queue worker retry failed error mailbox message',
  },
] as const satisfies readonly SectionDef[];

type SectionId = (typeof SECTIONS)[number]['id'];

/* ────────────────────────────────────────────────────────────── */
/*  Components                                                   */
/* ────────────────────────────────────────────────────────────── */

function matches(section: SectionDef, query: string): boolean {
  const q = query.trim().toLowerCase();
  if (!q) return true;
  return `${section.label} ${section.description} ${section.keywords ?? ''}`.toLowerCase().includes(q);
}

function SidebarNav({
  active,
  onChange,
}: {
  active: SectionId;
  onChange: (id: SectionId) => void;
}) {
  const [query, setQuery] = useState('');
  const visible = SECTIONS.filter((section) => matches(section, query));
  const tabRefs = useRef<Partial<Record<SectionId, HTMLButtonElement | null>>>({});

  const mobile = useIsMobile();
  const selected = visible.some((item) => item.id === active) ? active : visible[0]?.id;

  useEffect(() => {
    if (mobile) tabRefs.current[active]?.scrollIntoView({ inline: 'nearest', block: 'nearest' });
  }, [active, mobile, query]);

  function choose(id: SectionId) {
    onChange(id);
    if (mobile) setQuery('');
  }

  // Arrow keys move between tabs (and select them), as a vertical tablist should.
  const handleKeyDown = (event: KeyboardEvent<HTMLButtonElement>, id: SectionId) => {
    const keys = ['ArrowDown', 'ArrowUp', 'ArrowRight', 'ArrowLeft', 'Home', 'End'];
    if (!keys.includes(event.key) || visible.length === 0) return;
    event.preventDefault();
    const index = visible.findIndex((section) => section.id === id);
    const forward = event.key === 'ArrowDown' || event.key === 'ArrowRight';
    const next =
      event.key === 'Home'
        ? visible[0]
        : event.key === 'End'
          ? visible[visible.length - 1]
          : visible[(index + (forward ? 1 : -1) + visible.length) % visible.length];
    onChange(next.id);
    tabRefs.current[next.id]?.focus();
  };

  return (
    <aside className={styles.sidebar}>
      <h1 className={styles.title}>Settings</h1>
      <label className={styles.search}>
        <MagnifyingGlass size={15} aria-hidden="true" />
        <input
          type="search"
          value={query}
          placeholder="Find a setting"
          aria-label="Find a setting"
          onChange={(event) => setQuery(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === 'Enter' && visible[0]) {
              choose(visible[0].id);
              tabRefs.current[visible[0].id]?.focus();
            }
            if (event.key === 'Escape') setQuery('');
          }}
        />
      </label>

      <nav className={styles.nav} role="tablist" aria-orientation={mobile ? 'horizontal' : 'vertical'} aria-label="Settings sections">
        {GROUPS.map((group) => {
          const sections = visible.filter((section) => section.group === group.id);
          if (sections.length === 0) return null;
          return (
            <div key={group.id} className={styles.navGroup} role="presentation">
              <span className={styles.navGroupLabel}>{group.label}</span>
              {sections.map((section) => {
                const isActive = active === section.id;
                const Icon = section.icon;
                return (
                  <button
                    key={section.id}
                    ref={(el) => {
                      tabRefs.current[section.id] = el;
                    }}
                    type="button"
                    role="tab"
                    id={`settings-tab-${section.id}`}
                    aria-selected={isActive}
                    aria-controls="settings-panel"
                    tabIndex={section.id === selected ? 0 : -1}
                    title={section.description}
                    className={`${styles.navItem} ${isActive ? styles.navItemActive : ''}`}
                    onClick={() => choose(section.id)}
                    onKeyDown={(event) => handleKeyDown(event, section.id)}>
                    <Icon size={18} weight={isActive ? 'fill' : 'regular'} className={styles.navIcon} />
                    <span className={styles.navLabel}>{section.label}</span>
                  </button>
                );
              })}
            </div>
          );
        })}
        {visible.length === 0 && <p role="status" className={styles.navEmpty}>No settings match "{query}".</p>}
      </nav>
    </aside>
  );
}

function isSectionId(value: string | null): value is SectionId {
  return SECTIONS.some((section) => section.id === value);
}

export default function Settings() {
  const [searchParams, setSearchParams] = useSearchParams();

  // ?section= keeps sections linkable now that they aren't routes of their own
  const sectionParam = searchParams.get('section');
  const activeSection: SectionId = isSectionId(sectionParam) ? sectionParam : 'general';

  // switching sections drops any section-scoped params (e.g. loans' ?account=)
  const handleSectionChange = (id: SectionId) => {
    setSearchParams(id === 'general' ? {} : { section: id }, { replace: true });
  };

  const section: SectionDef = SECTIONS.find((s) => s.id === activeSection) ?? SECTIONS[0];
  const Section = section.component;

  return (
    <section className={styles.page}>
      <SidebarNav
        active={activeSection}
        onChange={handleSectionChange}
      />

      <div
        className={styles.sectionContent}
        key={activeSection}
        id="settings-panel"
        role="tabpanel"
        aria-label={section.label}>
        {!section.ownHeader && (
          <header className={styles.sectionHeader}>
            <SettingsTitle icon={section.icon}>{section.label}</SettingsTitle>
            <p>{section.description}</p>
          </header>
        )}

        <Suspense fallback={<AppLoader />}>
          <Section />
        </Suspense>
      </div>
    </section>
  );
}

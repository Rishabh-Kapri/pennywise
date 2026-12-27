import { useCanEdit } from '@/features/sharing/useCanEdit';
import { ArrowRight, ArrowsClockwise, CaretDown, CaretRight, ChatCenteredText, Code, EnvelopeSimple } from '@phosphor-icons/react';
import { useEffect, useMemo, useState } from 'react';
import { Link } from 'react-router-dom';
import { useAppSelector } from '@/app/hooks';
import { selectIsDemoUser } from '@/features/auth/store/authSlice';
import { selectSelectedBudget } from '@/features/budget/store/budgetSlice';
import { isOwner } from '@/features/sharing/types';
import { fetchAIModels } from '@/features/onboarding/api';
import type { AIModel } from '@/features/onboarding/types';
import { errorMessage, toast } from '@/utils';
import { formatCurrency } from '@/utils/format';
import { formatAgo } from '../jobTime';
import { useReviewInbox } from '../hooks/useReviewInbox';
import { fetchPipelines } from '../pipelineApi';
import { REVIEW_LIMIT, continueMessage, createFromReview, dismissMessage, rerunMessages, samePayment } from '../reviewApi';
import {
  REASON_LABELS,
  canContinueReview,
  foreignCurrency,
  needsINR,
  choosableAccounts,
  choosableCategories,
  prefill,
  reasonOf,
  toChoice,
  type ReasonGroup,
  type ReviewForm,
} from '../reviewForm';
import type { InboundMessage, RerunStep } from '../types/job.types';
import type { PipelineStep } from '../types/pipeline.types';
import { MessageReviewPanel } from './MessageReviewPanel';
import { Button, Input, Select, buttonClassName } from '@/components/common';
import styles from './Jobs.module.css';
import view from './ReviewView.module.css';

const SOURCE_ICON = { email: EnvelopeSimple, sms: ChatCenteredText, api: Code } as const;

const RERUN_STEPS: { id: RerunStep; label: string }[] = [
  { id: 'check', label: 'From the start' },
  { id: 'extract', label: 'From reading the details' },
  { id: 'predict', label: 'From picking the category' },
];

/** "Swiggy · ₹420", else the message's first line. */
function title(message: InboundMessage): string {
  const review = message.review;
  const e = review?.draft?.entities ?? review?.entities;
  const merchant = e?.merchant || review?.suggestion?.payeeName;
  const amount = e?.amount
    ? needsINR(review)
      ? [foreignCurrency(review), Math.abs(e.amount)].filter(Boolean).join(' ')
      : formatCurrency(Math.abs(e.amount))
    : '';
  if (merchant && amount) return `${merchant} · ${amount}`;
  if (merchant || amount) return merchant || amount;
  const firstLine = review?.text?.split('\n').find((line) => line.trim() !== '');
  return firstLine?.trim() || 'A bank message';
}

/** What the model said and what failed, beyond the reason above. */
function Explanation({ message }: { message: InboundMessage }) {
  const review = message.review;
  if (!review) return null;
  const suggestion = review.suggestion;
  return (
    <>
      {suggestion?.reasoning && (
        <p className={view.note}>
          <span className={styles.muted}>The model said: </span>
          {suggestion.reasoning}
        </p>
      )}
      {review.error && <pre className={view.error}>{review.error}</pre>}
    </>
  );
}

interface RerunPickerProps {
  step: RerunStep;
  onStep: (step: RerunStep) => void;
  modelId: string;
  onModel: (id: string) => void;
  steps: PipelineStep[];
  models: AIModel[];
}

/** The adapter the budget runs a step with, which a picked model runs on. */
function stepAdapter(steps: PipelineStep[], step: RerunStep) {
  const pipelineStep = steps.find((s) => s.id === step);
  return pipelineStep?.adapters.find((a) => a.id === pipelineStep.effective.adapter);
}

/** The rerun's choice: the budget's adapter with the picked model, or nothing to keep the usual. */
function rerunChoice(steps: PipelineStep[], step: RerunStep, modelId: string) {
  const adapter = stepAdapter(steps, step);
  return modelId && adapter ? { adapter: adapter.id, modelId } : {};
}

/** Where to start again from, and which of the user's models runs that step this time. */
function RerunPicker({ step, onStep, modelId, onModel, steps, models }: RerunPickerProps) {
  const adapter = stepAdapter(steps, step);
  const usable = adapter?.usesModel ? models.filter((m) => m.enabled && m.kind === adapter.modelKind) : [];
  return (
    <>
      <Select
        aria-label="Run again from"
        value={step}
        onChange={(event) => {
          onStep(event.target.value as RerunStep);
          onModel('');
        }}
      >
        {RERUN_STEPS.map((s) => (
          <option key={s.id} value={s.id}>
            {s.label}
          </option>
        ))}
      </Select>
      {usable.length > 0 && (
        <Select aria-label="Model" value={modelId} onChange={(event) => onModel(event.target.value)}>
          <option value="">Usual model</option>
          {usable.map((m) => (
            <option key={m.id} value={m.id}>
              {m.slug}
            </option>
          ))}
        </Select>
      )}
    </>
  );
}

interface ReviewFormFieldsProps {
  form: ReviewForm;
  onChange: (form: ReviewForm) => void;
  /** Bulk sets only payee and category; each message keeps its own amount, account and date. */
  bulk?: boolean;
}

function ReviewFormFields({ form, onChange, bulk = false }: ReviewFormFieldsProps) {
  const accounts = useAppSelector((state) => state.accounts.allAccounts);
  const categories = useAppSelector((state) => state.categories.allCategories);
  const payees = useAppSelector((state) => state.payees.allPayees);
  const set = (patch: Partial<ReviewForm>) => onChange({ ...form, ...patch });
  const payeeNames = useMemo(
    () => payees.filter((p) => !p.deleted && !p.transferAccountId).map((p) => p.name),
    [payees],
  );

  return (
    <div className={view.form}>
      <label className={view.field}>
        <span>Payee</span>
        <Input
          list="review-payees"
          value={form.payeeName}
          onChange={(event) => set({ payeeName: event.target.value })}
        />
        <datalist id="review-payees">
          {payeeNames.map((name) => (
            <option key={name} value={name} />
          ))}
        </datalist>
      </label>
      <label className={view.field}>
        <span>Category</span>
        <Select value={form.categoryId} onChange={(event) => set({ categoryId: event.target.value })}>
          <option value="">Choose…</option>
          {choosableCategories(categories).map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
            </option>
          ))}
        </Select>
      </label>
      {!bulk && (
        <>
          <label className={view.field}>
            <span>Account</span>
            <Select value={form.accountId} onChange={(event) => set({ accountId: event.target.value })}>
              <option value="">Choose…</option>
              {choosableAccounts(accounts).map((a) => (
                <option key={a.id} value={a.id}>
                  {a.name}
                  {a.suffix ? ` ··${a.suffix}` : ''}
                </option>
              ))}
            </Select>
          </label>
          <label className={view.field}>
            <span>Amount in INR</span>
            <Input inputMode="decimal" value={form.amount} onChange={(event) => set({ amount: event.target.value })} />
          </label>
          <label className={view.field}>
            <span>Money</span>
            <Select
              value={form.direction}
              onChange={(event) => set({ direction: event.target.value as ReviewForm['direction'] })}
            >
              <option value="debit">Went out</option>
              <option value="credit">Came in</option>
            </Select>
          </label>
          <label className={view.field}>
            <span>Date</span>
            <Input type="date" value={form.date} onChange={(event) => set({ date: event.target.value })} />
          </label>
        </>
      )}
    </div>
  );
}

interface ReviewItemProps {
  message: InboundMessage;
  open: boolean;
  onToggle: () => void;
  selected: boolean;
  onSelect: (on: boolean) => void;
  busy: boolean;
  /** Runs an action and reloads; resolves false when it failed. */
  run: (work: () => Promise<unknown>, done: string, failed: string) => Promise<boolean>;
  steps: PipelineStep[];
  models: AIModel[];
}

function RefetchGmail({ messages, busy, run, onQueued }: Pick<ReviewItemProps, 'busy' | 'run'> & {
  messages: InboundMessage[];
  onQueued?: (ids: string[]) => void;
}) {
  const budget = useAppSelector(selectSelectedBudget);
  const gmail = messages.filter((m) => m.source === 'email' && m.provider === 'gmail');
  if (!isOwner(budget?.role) || !gmail.length) return null;

  const refetch = async () => {
    const queued: string[] = [];
    const failures: string[] = [];
    // Keep requests short and isolate failures when a mailbox is unavailable.
    for (let i = 0; i < gmail.length; i += 4) {
      await Promise.all(gmail.slice(i, i + 4).map(async ({ id }) => {
        try {
          const result = await rerunMessages({ messageIds: [id], from: 'check', refetchGmail: true });
          if (result.queued) queued.push(id);
          else failures.push(result.skipped[0]?.reason ?? 'Message skipped.');
        } catch (err) {
          failures.push(errorMessage(err, 'Check your Gmail connection.'));
        }
      }));
    }
    if (!queued.length) throw new Error(failures[0]);
    onQueued?.(queued);
    if (failures.length) toast.error(`${failures.length} skipped`, { description: failures[0] });
  };

  return (
    <Button variant="secondary" disabled={busy}
      onClick={() => void run(refetch, 'Gmail messages queued for processing', "Couldn't re-fetch from Gmail")}>
      <EnvelopeSimple size={16} />
      Re-fetch from Gmail{messages.length > 1 ? ` (${gmail.length})` : ''}
    </Button>
  );
}

function ReviewItem({ message, open, onToggle, selected, onSelect, busy, run, steps, models }: ReviewItemProps) {
  const isDemoUser = useAppSelector(selectIsDemoUser);
  const canEdit = useCanEdit() && !isDemoUser;
  const accounts = useAppSelector((state) => state.accounts.allAccounts);
  const categories = useAppSelector((state) => state.categories.allCategories);
  const [form, setForm] = useState<ReviewForm | null>(null);
  const [rerunFrom, setRerunFrom] = useState<RerunStep>('predict');
  const [modelId, setModelId] = useState('');
  const review = message.review;
  const Icon = SOURCE_ICON[message.source as keyof typeof SOURCE_ICON] ?? EnvelopeSimple;
  const canCreate = Boolean(review?.draft);
  const canContinue = canContinueReview(review);

  // Filled once it opens, from what the pipeline knew then.
  useEffect(() => {
    if (open && !form) setForm(prefill(message, choosableAccounts(accounts), choosableCategories(categories)));
  }, [open, form, message, accounts, categories]);

  const create = () => {
    if (!form) return;
    const choice = toChoice(form);
    if (typeof choice === 'string') {
      toast.error(choice);
      return;
    }
    void run(() => createFromReview(message.id, choice), 'Creating the transaction', "Couldn't create it");
  };

  const dismiss = () => {
    if (!window.confirm("Mark this as not a transaction? It won't come back here.")) return;
    void run(() => dismissMessage(message.id), 'Dismissed', "Couldn't dismiss it");
  };

  const rerun = () =>
    void run(
      async () => {
        const result = await rerunMessages({
          messageIds: [message.id],
          from: rerunFrom,
          ...rerunChoice(steps, rerunFrom, modelId),
        });
        if (result.queued === 0) throw new Error(result.skipped[0]?.reason ?? 'It was skipped.');
      },
      'Running it again',
      "Couldn't run it again",
    );

  return (
    <li className={view.item}>
      <div className={view.itemRow}>
        {canEdit && (
          <input
            type="checkbox"
            className={view.check}
            aria-label={`Select ${title(message)}`}
            checked={selected}
            onChange={(event) => onSelect(event.target.checked)}
          />
        )}
        <button type="button" className={view.itemButton} aria-expanded={open} onClick={onToggle}>
          {open ? <CaretDown size={14} aria-hidden /> : <CaretRight size={14} aria-hidden />}
          <Icon size={16} className={styles.muted} aria-hidden />
          <span className={view.itemTitle}>{title(message)}</span>
          {review?.entities?.account && <span className={`${view.itemMeta} ${view.itemAccount}`}>{review.entities.account}</span>}
          <span className={view.itemMeta}>{formatAgo(message.reportedAt)}</span>
        </button>
      </div>

      {open && (
        <div className={view.detail}>
          <MessageReviewPanel reason={message.reason ?? ''} review={review} loading={false}>
            <Explanation message={message} />
          </MessageReviewPanel>

          {canEdit && (
            <div className={view.side}>
              {canCreate && form ? (
                <>
                  {review?.reason === 'possible_duplicate' && review.duplicateOf && (
                    <div className={styles.actions}>
                      <Button
                        variant="primary"
                        disabled={busy}
                        onClick={() =>
                          void run(() => samePayment(message.id), 'Linked to the payment you have', "Couldn't link it")
                        }>
                        Same payment
                      </Button>
                      <Link className={buttonClassName({ variant: 'secondary' })} to={`/transactions/${review.duplicateOf}`}>
                        View it
                      </Link>
                    </div>
                  )}
                  {form.requiresINR && <p>Enter the amount charged or received in INR.</p>}
                  <ReviewFormFields form={form} onChange={setForm} />
                  <div className={styles.actions}>
                    <Button variant={review?.duplicateOf ? 'secondary' : 'primary'} disabled={busy} onClick={create}>
                      Create transaction
                    </Button>
                    {canContinue && (
                      <Button
                        variant="secondary"
                        disabled={busy}
                        onClick={() =>
                          void run(() => continueMessage(message.id), 'Carrying on', "Couldn't continue it")
                        }
                      >
                        <ArrowRight size={16} />
                        {review?.reason === 'possible_duplicate' ? 'Continue anyway' : 'Continue as read'}
                      </Button>
                    )}
                  </div>
                </>
              ) : (
                <>
                  <p className={styles.muted}>Its details weren't read. Run it again, or add it on the Transactions page and mark this not a transaction.</p>
                  {canContinue && (
                    <div className={styles.actions}>
                      <Button
                        variant="secondary"
                        disabled={busy}
                        onClick={() =>
                          void run(() => continueMessage(message.id), 'Carrying on', "Couldn't continue it")
                        }
                      >
                        <ArrowRight size={16} />
                        Continue
                      </Button>
                    </div>
                  )}
                </>
              )}

              <div className={styles.actions}>
                <RefetchGmail messages={[message]} busy={busy} run={run} />
                <RerunPicker
                  step={rerunFrom}
                  onStep={setRerunFrom}
                  modelId={modelId}
                  onModel={setModelId}
                  steps={steps}
                  models={models}
                />
                <Button variant="secondary" disabled={busy} onClick={rerun}>
                  <ArrowsClockwise size={16} />
                  Run again
                </Button>
              </div>
              <Button variant="ghost" size="sm" disabled={busy} onClick={dismiss}>
                Not a transaction
              </Button>
            </div>
          )}
        </div>
      )}
    </li>
  );
}

/**
 * Review: every bank message parked for a person, grouped by why. Each opens
 * beside a form filled from what the pipeline read, so it can be created,
 * carried on, run again (from a step, with another model) or dismissed without
 * leaving the page. Several can be settled at once.
 */
export function ReviewView() {
  const isDemoUser = useAppSelector(selectIsDemoUser);
  const canEdit = useCanEdit() && !isDemoUser;
  const accounts = useAppSelector((state) => state.accounts.allAccounts);
  const categories = useAppSelector((state) => state.categories.allCategories);
  const { items, count, loaded, reload } = useReviewInbox(REVIEW_LIMIT);
  const [openId, setOpenId] = useState<string | null>(null);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [busy, setBusy] = useState(false);
  const [steps, setSteps] = useState<PipelineStep[]>([]);
  const [models, setModels] = useState<AIModel[]>([]);
  const [bulkForm, setBulkForm] = useState<ReviewForm>({
    payeeName: '',
    categoryId: '',
    accountId: '',
    amount: '',
    direction: 'debit',
    date: '',
  });
  const [bulkFrom, setBulkFrom] = useState<RerunStep>('predict');
  const [bulkModel, setBulkModel] = useState('');

  useEffect(() => {
    if (!canEdit) return;
    fetchPipelines()
      .then((catalog) => setSteps(catalog.pipelines.find((p) => p.id === 'message')?.steps ?? []))
      .catch(() => undefined);
    fetchAIModels()
      .then(setModels)
      .catch(() => undefined);
  }, [canEdit]);

  // Selections of messages that have left Review go with them.
  useEffect(() => {
    setSelected((current) => {
      const ids = new Set(items.map((m) => m.id));
      const kept = new Set([...current].filter((id) => ids.has(id)));
      return kept.size === current.size ? current : kept;
    });
  }, [items]);

  const groups = useMemo(() => {
    const byReason = new Map<ReasonGroup, InboundMessage[]>();
    for (const message of items) {
      const reason = reasonOf(message);
      byReason.set(reason, [...(byReason.get(reason) ?? []), message]);
    }
    return (Object.keys(REASON_LABELS) as ReasonGroup[]).flatMap((reason) => {
      const messages = byReason.get(reason);
      return messages ? [{ reason, messages }] : [];
    });
  }, [items]);

  const run = async (work: () => Promise<unknown>, done: string, failed: string) => {
    setBusy(true);
    try {
      await work();
      toast.success(done);
      return true;
    } catch (err) {
      toast.error(failed, { description: errorMessage(err, 'Please try again.') });
      return false;
    } finally {
      setBusy(false);
      reload();
    }
  };

  const select = (id: string, on: boolean) =>
    setSelected((current) => {
      const next = new Set(current);
      if (on) next.add(id);
      else next.delete(id);
      return next;
    });
  const selectGroup = (messages: InboundMessage[], on: boolean) =>
    setSelected((current) => {
      const next = new Set(current);
      for (const m of messages) {
        if (on) next.add(m.id);
        else next.delete(m.id);
      }
      return next;
    });

  const chosen = items.filter((m) => selected.has(m.id));

  /** One request each, so one bad message doesn't stop the rest. */
  const each = async (work: (message: InboundMessage) => Promise<unknown>, verb: string) => {
    setBusy(true);
    let done = 0;
    const problems: string[] = [];
    for (const message of chosen) {
      try {
        await work(message);
        done++;
      } catch (err) {
        problems.push(`${title(message)}: ${errorMessage(err, 'it failed')}`);
      }
    }
    setBusy(false);
    setSelected(new Set());
    reload();
    if (done > 0) toast.success(`${verb} ${done} of ${chosen.length}`);
    if (problems.length > 0) {
      toast.error(`${problems.length} couldn't be done`, { description: problems.slice(0, 3).join('\n') });
    }
  };

  const bulkCreate = () => {
    if (!bulkForm.payeeName.trim() || !bulkForm.categoryId) {
      toast.error('Enter a payee and choose a category.');
      return;
    }
    void each(async (message) => {
      if (needsINR(message.review)) throw new Error('Open this message and enter the amount in INR.');
      if (!message.review?.draft) throw new Error("its details weren't read");
      const own = prefill(message, choosableAccounts(accounts), choosableCategories(categories));
      const choice = toChoice({ ...own, payeeName: bulkForm.payeeName, categoryId: bulkForm.categoryId });
      if (typeof choice === 'string') throw new Error(choice);
      await createFromReview(message.id, choice);
    }, 'Creating');
  };

  const bulkDismiss = () => {
    if (!window.confirm(`Mark ${chosen.length} as not transactions? They won't come back here.`)) return;
    void each((message) => dismissMessage(message.id), 'Dismissed');
  };

  const bulkRerun = () =>
    void run(
      async () => {
        const result = await rerunMessages({
          messageIds: chosen.map((m) => m.id),
          from: bulkFrom,
          ...rerunChoice(steps, bulkFrom, bulkModel),
        });
        setSelected(new Set());
        if (result.skipped.length > 0) {
          toast.error(`${result.skipped.length} weren't run again`, {
            description: result.skipped
              .slice(0, 3)
              .map((s) => s.reason)
              .join('\n'),
          });
        }
        if (result.queued === 0) throw new Error('None could be run again.');
      },
      'Running them again',
      "Couldn't run them again",
    );

  if (!loaded) return <div className={styles.empty}>Loading…</div>;
  if (items.length === 0) {
    return <div className={styles.empty}>Nothing to review. Messages the pipeline isn't sure about show up here.</div>;
  }

  return (
    <div className={view.root}>
      <p className={styles.muted}>
        {count > items.length ? `The newest ${items.length} of ${count} to review.` : `${count} to review.`}
      </p>

      {canEdit && chosen.length > 0 && (
        <div className={view.bulk} role="region" aria-label="Selected messages">
          <strong>{chosen.length} selected</strong>
          <ReviewFormFields form={bulkForm} onChange={setBulkForm} bulk />
          <div className={styles.actions}>
            <Button variant="primary" disabled={busy} onClick={bulkCreate}>
              Create {chosen.length}
            </Button>
            <RefetchGmail messages={chosen} busy={busy} run={run}
              onQueued={(ids) => setSelected((old) => new Set([...old].filter((id) => !ids.includes(id))))} />
            <RerunPicker
              step={bulkFrom}
              onStep={setBulkFrom}
              modelId={bulkModel}
              onModel={setBulkModel}
              steps={steps}
              models={models}
            />
            <Button variant="secondary" disabled={busy} onClick={bulkRerun}>
              <ArrowsClockwise size={16} />
              Run again
            </Button>
            <Button variant="ghost" size="sm" disabled={busy} onClick={bulkDismiss}>
              Not transactions
            </Button>
            <Button variant="ghost" size="sm" disabled={busy} onClick={() => setSelected(new Set())}>
              Clear
            </Button>
          </div>
        </div>
      )}

      {groups.map(({ reason, messages }) => {
        const all = messages.every((m) => selected.has(m.id));
        return (
          <section key={reason} className={view.group}>
            <header className={view.groupHeader}>
              {canEdit && (
                <input
                  type="checkbox"
                  className={view.check}
                  aria-label={`Select every message under ${REASON_LABELS[reason]}`}
                  checked={all}
                  onChange={(event) => selectGroup(messages, event.target.checked)}
                />
              )}
              <h3>{REASON_LABELS[reason]}</h3>
              <span className={styles.muted}>{messages.length}</span>
            </header>
            <ul className={view.list}>
              {messages.map((message) => (
                <ReviewItem
                  key={`${message.id}:${message.reportJobId}`}
                  message={message}
                  open={openId === message.id}
                  onToggle={() => setOpenId((current) => (current === message.id ? null : message.id))}
                  selected={selected.has(message.id)}
                  onSelect={(on) => select(message.id, on)}
                  busy={busy}
                  run={run}
                  steps={steps}
                  models={models}
                />
              ))}
            </ul>
          </section>
        );
      })}
    </div>
  );
}

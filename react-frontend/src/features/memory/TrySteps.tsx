import { useState, type ReactNode } from 'react';
import { CaretRight, CheckCircle, CircleNotch, WarningCircle } from '@phosphor-icons/react';
import { useAppSelector } from '@/app/hooks';
import { filterText, requestParts, splitHidden, type SentRequest } from '@/features/jobs/sentRequest';
import { rupees } from '@/features/transactions/split';
import { formatConfidence, formatTokens, formatUsd } from '@/utils/format';
import {
  alikeText,
  appliesText,
  checkText,
  endText,
  fileKindText,
  nameText,
  olderText,
  rowCount,
  seconds,
  sourceText,
  STEPS,
  type Alike,
  type History,
  type Receipt,
  type Statement,
  type TryCall,
  type TryStep,
  type TryVector,
} from './tryOut';
import styles from './TryItOut.module.css';

type CategoryName = (id?: string) => string;

function useCategoryName(): CategoryName {
  const categories = useAppSelector((state) => state.categories.allCategories);
  return (id) => (id ? (categories.find((c) => c.id === id)?.name ?? 'A category') : 'No category fits');
}

function Fold({ label, children }: { label: ReactNode; children: ReactNode }) {
  const [open, setOpen] = useState(false);
  return (
    <div>
      <button type="button" className={styles.fold} aria-expanded={open} onClick={() => setOpen(!open)}>
        <CaretRight size={14} className={open ? styles.caretOpen : styles.caret} />
        <span>{label}</span>
      </button>
      {open && <div className={styles.foldBody}>{children}</div>}
    </div>
  );
}

function Text({ text }: { text: string }) {
  return (
    <div className={styles.text}>
      {splitHidden(text).map((piece, index) => (piece.hidden ? <mark key={index}>{piece.text}</mark> : piece.text))}
    </div>
  );
}

/** One model call: exactly what left, and what came back. */
function Call({ call }: { call: TryCall }) {
  const { message, others } = requestParts(call as unknown as SentRequest);
  const facts = [
    call.cloud ? 'cloud model' : 'on your server',
    seconds(call.latencyMs),
    call.inputTokens !== undefined && `${formatTokens(call.inputTokens)} in, ${formatTokens(call.outputTokens ?? 0)} out`,
    call.costMicros ? formatUsd(call.costMicros) : '',
  ].filter(Boolean);
  return (
    <Fold
      label={
        <>
          What {call.model} saw and said <span className={styles.muted}>{facts.join(' · ')}</span>
        </>
      }
    >
      {call.filter && <p className={styles.muted}>{filterText({ filter: call.filter } as SentRequest)}</p>}
      <h5>Sent</h5>
      <Text text={message || 'Only the instructions.'} />
      {others.map((part, index) => (
        <Fold key={index} label={`The ${part.title}`}>
          <Text text={part.text} />
        </Fold>
      ))}
      <h5>Answered</h5>
      <Text text={call.reply || call.error || 'Nothing.'} />
    </Fold>
  );
}

function Facts({ rows }: { rows: [string, ReactNode][] }) {
  return (
    <dl className={styles.facts}>
      {rows.map(([label, value]) => (
        <div key={label}>
          <dt>{label}</dt>
          <dd>{value || 'Not found'}</dd>
        </div>
      ))}
    </dl>
  );
}

function AlikeList({ found }: { found: Alike[] }) {
  if (found.length === 0) return <p className={styles.muted}>Nothing is remembered yet, so there is nothing to compare with.</p>;
  return (
    <>
      <ul className={styles.alike}>
        {found.map((item, index) => (
          <li key={index}>
            <span className={styles.alikeText}>
              <span>{item.text}</span>
              <span className={styles.muted}>{alikeText(item)}</span>
            </span>
            <span className={styles.bar} aria-hidden="true">
              <span style={{ width: `${Math.max(0, Math.min(1, item.score)) * 100}%` }} />
            </span>
            <span className={styles.score}>{item.score.toFixed(2)}</span>
          </li>
        ))}
      </ul>
      {found.some((item) => !item.byMeaning) && (
        <p className={styles.muted}>Some of these have no embedding from this model, so only their spelling was compared.</p>
      )}
    </>
  );
}

function Vector({ vector }: { vector: TryVector }) {
  if (!vector.model) return <p>No embedding model is set up, so only spelling is compared.</p>;
  return (
    <>
      <p>
        “{vector.text}” became {vector.size?.toLocaleString('en-IN')} numbers with {vector.model}.
      </p>
      <code className={styles.numbers}>[{vector.numbers?.map((n) => n.toFixed(3)).join(', ')}, …]</code>
    </>
  );
}

function Items({ receipt, categoryName }: { receipt: Receipt; categoryName?: CategoryName }) {
  if (!receipt.items?.length) return <p>No items were found.</p>;
  return (
    <ul className={styles.items}>
      {receipt.items.map((item, index) => (
        <li key={index}>
          <span className={styles.alikeText}>
            <span>{item.name}</span>
            {item.what && item.what !== item.name.toLowerCase() && <span className={styles.muted}>{item.what}</span>}
          </span>
          {categoryName && (
            <span className={item.categoryId ? undefined : styles.muted}>
              {item.ask ? 'You decide: people file this differently' : categoryName(item.categoryId)}
            </span>
          )}
          <span className={styles.score}>{rupees(item.amount)}</span>
        </li>
      ))}
    </ul>
  );
}

/** The payee history a prediction was given, as its model read it: line 1 is the one it is told to follow. */
function PeopleHistory({ history }: { history: History }) {
  return (
    <section className={styles.name} aria-label="Payee history">
      <span>Payee history it was shown</span>
      <span className={styles.muted}>
        UPI payments to people of {rupees(Math.round(history.from))} to {rupees(Math.round(history.to))}, last {history.months} months. For a person,
        when the message doesn't say what it was for, the model is told to use the category of line 1.
      </span>
      <ol className={styles.items}>
        {history.groups.map((group, index) => (
          <li key={index}>
            <span className={styles.score}>{index + 1}.</span>
            <span className={styles.alikeText}>
              <span>{group.category}</span>
              <span className={styles.muted}>{group.payee}</span>
            </span>
            <span className={styles.score}>
              {group.payments} {group.payments === 1 ? 'payment' : 'payments'}
              {group.sameTime ? `, ${group.sameTime} at about this time of day` : ''}
            </span>
          </li>
        ))}
      </ol>
    </section>
  );
}

const money = (amount?: number) => (amount === undefined ? '' : rupees(amount));

function StatementRead({ statement }: { statement: Statement }) {
  return (
    <>
      <p>{checkText(statement)}</p>
      {statement.reasons?.map((reason) => <p key={reason} className={styles.muted}>{reason[0].toUpperCase() + reason.slice(1)}.</p>)}
      {statement.sections.map((section, index) => (
        <div key={index} className={styles.stepBody}>
          <Facts
            rows={[
              ['Account', [section.accountLabel, section.accountNumber].filter(Boolean).join(' ')],
              ['Kind', { bank: 'Bank account', card: 'Credit card' }[section.kind ?? '']],
              ['Period', [section.periodStart, section.periodEnd].filter(Boolean).join(' to ')],
              ['Opening balance', money(section.openingBalance)],
              ['Closing balance', money(section.closingBalance ?? section.totalDue)],
            ]}
          />
          <Fold label={`${section.rows?.length ?? 0} rows`}>
            <div className={styles.table}>
              <table>
                <thead>
                  <tr>
                    <th>Date</th>
                    <th>Description</th>
                    <th>Out</th>
                    <th>In</th>
                    <th>Balance</th>
                  </tr>
                </thead>
                <tbody>
                  {section.rows?.map((row, at) => (
                    <tr key={at}>
                      <td>{row.date}</td>
                      <td>{row.description || row.payee}</td>
                      <td>{row.direction === 'debit' ? rupees(row.amount) : ''}</td>
                      <td>{row.direction === 'credit' ? rupees(row.amount) : ''}</td>
                      <td>{money(row.balance)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </Fold>
        </div>
      ))}
    </>
  );
}

function Output({ step }: { step: TryStep }) {
  const categoryName = useCategoryName();
  if (!step.output) return null;
  switch (step.step) {
    case 'check': {
      const { isTransaction, messageType, type, confidence } = step.output;
      return (
        <Facts
          rows={[
            ['A payment', isTransaction ? 'Yes' : 'No'],
            ['Kind', messageType?.replace('_', ' ')],
            ['Money', { debit: 'Out', credit: 'In' }[type ?? '']],
            ['How sure', confidence === undefined ? 'Not given' : formatConfidence(confidence)],
          ]}
        />
      );
    }
    case 'extract': {
      const { merchant, amount, account, timestamp } = step.output;
      return (
        <Facts
          rows={[
            ['Paid to', merchant],
            ['Amount', amount ? rupees(Math.abs(amount)) : ''],
            ['Account', account],
            ['Date', timestamp?.startsWith('0001') ? '' : timestamp?.slice(0, 10)],
          ]}
        />
      );
    }
    case 'verify':
      return (
        <Facts
          rows={[
            ['Details match', step.output.valid ? 'Yes' : 'No'],
            ['How sure', formatConfidence(step.output.confidence)],
            ['Paid by', step.output.channel],
            ['UPI ID', step.output.vpa || 'None'],
          ]}
        />
      );
    case 'lookup': {
      const { found, names } = step.output;
      return (
        <>
          <p>
            {found
              ? `Found: ${found.payeeName}, in ${found.categoryName}.`
              : names.length
                ? 'No settled answer, so a model decides.'
                : "How it was paid isn't known, so there is no name to look up."}
          </p>
          {found && !names.some((n) => n.settled) && (
            <p className={styles.muted}>{olderText(found)}</p>
          )}
          {names.map((n) => (
            <div key={n.name} className={styles.name}>
              <span className={styles.key}>{n.name}</span>
              <span className={styles.muted}>{nameText(n)}</span>
              {n.past.length > 0 && (
                <ul className={styles.items}>
                  {n.past.map((past, index) => (
                    <li key={index}>
                      <span className={styles.alikeText}>
                        <span>{past.category}</span>
                        <span className={styles.muted}>{[past.payee, past.date, appliesText(past.applies)].filter(Boolean).join(' · ')}</span>
                      </span>
                      <span className={styles.score}>{past.amount ? rupees(past.amount) : ''}</span>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          ))}
        </>
      );
    }
    case 'predict': {
      const { payeeName, categoryName: chosen, confidence, reasoning, choices, people } = step.output;
      return (
        <>
          <Facts rows={[['Payee', payeeName], ['Category', chosen], ['How sure', formatConfidence(confidence)]]} />
          {reasoning && <p className={styles.muted}>{reasoning}</p>}
          {people && <PeopleHistory history={people} />}
          {choices && choices.length > 0 && <p className={styles.muted}>It was also shown your {choices.length} earlier choices for this payee, listed under Ask memory.</p>}
          {!people && !choices?.length && <p className={styles.muted}>It was shown no earlier payments.</p>}
        </>
      );
    }
    case 'identify':
      return (
        <>
          <p>{fileKindText(step.output.kind)}.</p>
          {step.output.why && <p className={styles.muted}>Because: {step.output.why}</p>}
        </>
      );
    case 'statement.extract':
    case 'statement.fallback':
      return <StatementRead statement={step.output} />;
    case 'read':
      return (
        <>
          <Facts rows={[['Shop', step.output.shop], ['Date', step.output.date], ['Total', rupees(step.output.total)]]} />
          <Items receipt={step.output} />
        </>
      );
    case 'categorize':
      return <Items receipt={step.output} categoryName={categoryName} />;
    case 'remember':
      return step.output.map((item) => (
        <Fold key={item.item} label={<>{item.item} <span className={styles.muted}>{item.alike[0] ? `closest: ${item.alike[0].text}, ${item.alike[0].score.toFixed(2)}` : 'nothing to compare with'}</span></>}>
          <Vector vector={item.vector} />
          <AlikeList found={item.alike} />
        </Fold>
      ));
    case 'again':
      return (
        <ul className={styles.items}>
          {step.output.map((pick, index) => (
            <li key={index}>
              <span className={styles.alikeText}>
                <span>{pick.item}</span>
                <span className={styles.muted}>{pick.like ? `like ${pick.like}` : 'like nothing filed before'}</span>
              </span>
              <span>{pick.disputed ? 'You decide: people file this differently' : categoryName(pick.categoryId)}</span>
            </li>
          ))}
        </ul>
      );
    case 'embed':
      return <Vector vector={step.output} />;
    case 'alike':
      return <AlikeList found={step.output} />;
    case 'end':
      return null;
  }
}

function End({ step }: { step: Extract<TryStep, { step: 'end' }> }) {
  const categoryName = useCategoryName();
  const end = step.output;
  if (!end) return null;
  return (
    <section className={styles.end} aria-label="What would happen">
      {'file' in end ? (
        <p>It is neither a statement nor a receipt, so nothing more was read. If that's wrong, choose what it is below.</p>
      ) : 'statement' in end ? (
        <>
          <p>{checkText(end.statement)}</p>
          {rowCount(end.statement) > 0 && (
            <p className={styles.muted}>
              {end.kept === 'statement.fallback' ? 'The second reading was better, so it' : 'This reading'} would wait for you in Reconcile, matched against your
              transactions.
            </p>
          )}
        </>
      ) : 'receipt' in end ? (
        <>
          <Items receipt={end.receipt} categoryName={categoryName} />
          <p>
            {end.split.problem ||
              `Suggested split: ${(end.split.parts ?? []).map((part) => `${categoryName(part.categoryId)} ${rupees(part.amount)}`).join(', ')}.`}
          </p>
        </>
      ) : (
        <>
          <p>{endText(end)}</p>
          {end.prediction && <p className={styles.muted}>{sourceText(end.prediction)}</p>}
        </>
      )}
      <p className={styles.muted}>Nothing was saved or learned.</p>
    </section>
  );
}

function StepIcon({ state }: { state: TryStep['state'] }) {
  if (state === 'running') return <CircleNotch size={20} className={styles.spin} />;
  if (state === 'failed') return <WarningCircle size={20} className={styles.bad} />;
  return <CheckCircle size={20} className={styles.good} />;
}

/** What it came to, then what each step did, in the order they ran. */
export function TrySteps({ steps }: { steps: TryStep[] }) {
  return (
    <ol className={styles.steps}>
      {[...steps.filter((s) => s.step === 'end'), ...steps.filter((s) => s.step !== 'end')].map((step) =>
        step.step === 'end' ? (
          <li key="end">
            <End step={step} />
          </li>
        ) : (
          <li key={step.step} className={styles.step} aria-label={STEPS[step.step].title}>
            <StepIcon state={step.state} />
            <div className={styles.stepBody}>
              <header>
                <h4>{STEPS[step.step].title}</h4>
                {step.ms !== undefined && <span className={styles.muted}>{seconds(step.ms)}</span>}
              </header>
              <p className={styles.muted}>{STEPS[step.step].about}</p>
              {step.state === 'running' && step.doing && <p role="status">{step.doing[0].toUpperCase() + step.doing.slice(1)}</p>}
              {step.error && <p role="alert">{step.error}</p>}
              {step.state !== 'failed' && <Output step={step} />}
              {step.calls?.map((call, index) => <Call key={index} call={call} />)}
            </div>
          </li>
        ),
      )}
    </ol>
  );
}

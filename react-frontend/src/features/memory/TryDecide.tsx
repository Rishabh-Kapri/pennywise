import { CheckCircle, WarningCircle, XCircle } from '@phosphor-icons/react';
import { rupees } from '@/features/transactions/split';
import { Fold } from './TryFold';
import { TryCalls } from './TryCalls';
import { dayText, eventDays, placeText, seconds, type CaseStep, type Decision, type Fact, type Gathered, type LifeEvent, type Situation } from './tryOut';
import styles from './TryItOut.module.css';

function Facts({ facts }: { facts: Fact[] }) {
  return (
    <ul className={styles.items}>
      {facts.map((fact, index) => (
        <li key={index}>
          <span className={styles.alikeText}>
            <span>{fact.text}</span>
            <span className={styles.muted}>
              {[dayText(fact.day), fact.category, ...(fact.tags ?? []).map((tag) => `#${tag}`)].filter(Boolean).join(' · ')}
            </span>
          </span>
          <span className={styles.score}>{fact.amount ? rupees(fact.amount) : ''}</span>
        </li>
      ))}
    </ul>
  );
}

function Events({ events }: { events: LifeEvent[] }) {
  return (
    <ul className={styles.items}>
      {events.map((event) => (
        <li key={event.text}>
          <span className={styles.alikeText}>
            <span>{event.text}</span>
            <span className={styles.muted}>{eventDays(event)}</span>
          </span>
        </li>
      ))}
    </ul>
  );
}

function SituationFacts({ situation: s }: { situation: Situation }) {
  return (
    <>
      <p>{s.events.length ? 'Going on around then:' : 'Nothing is going on around then.'}</p>
      {s.events.length > 0 && <Events events={s.events} />}
      <p>
        {s.usualCategory
          ? `This payee usually goes in ${s.usualCategory}.`
          : s.past.length
            ? 'Earlier choices for this payee don’t settle where it goes.'
            : 'Nobody has filed a payment to this payee yet.'}
        {s.repeats && ' About the same amount goes to it every month.'}
      </p>
      {s.past.length > 0 && (
        <Fold label={`${s.past.length} earlier ${s.past.length === 1 ? 'payment' : 'payments'}`}>
          <Facts facts={s.past} />
        </Fold>
      )}
      {!!s.purchases?.length && (
        <Fold label="Things you bought that may be like it">
          <Facts facts={s.purchases} />
        </Fold>
      )}
      {!!s.meanings?.length && <p className={styles.muted}>What words mean here: {s.meanings.join('; ')}</p>}
      {!!s.tags?.length && <p className={styles.muted}>Tags it may use: {s.tags.join(', ')}</p>}
    </>
  );
}

export function GatheredView({ gathered }: { gathered: Gathered }) {
  return (
    <>
      <SituationFacts situation={gathered} />
      {gathered.left.length > 0 && <p className={styles.muted}>Too far from this payment to matter: {gathered.left.map((event) => event.text).join('; ')}</p>}
      {!gathered.think && <p>There is nothing to weigh, so no model is asked.</p>}
    </>
  );
}

export function DecisionView({ decision }: { decision: Decision }) {
  return (
    <>
      <p>{decision.ask ? `It asks: “${decision.ask}”` : placeText(decision)}</p>
      <p className={styles.muted}>{decision.why}</p>
      {!decision.ask && (
        <p className={styles.muted}>
          {decision.event && `Part of: ${decision.event}. `}
          {decision.onlyThis ? 'It wouldn’t change where this payee usually goes.' : 'Approving it would count towards where this payee usually goes.'}
        </p>
      )}
      {decision.lookups?.map((lookup, index) => (
        <Fold key={index} label={`Looked for “${lookup.for}” in your ${lookup.in}: ${lookup.found.length} found`}>
          {lookup.found.length ? <Facts facts={lookup.found} /> : <p className={styles.muted}>Nothing.</p>}
        </Fold>
      ))}
    </>
  );
}

function CaseRow({ step }: { step: CaseStep }) {
  const result = step.output;
  const payment = result?.situation.payment;
  const wrong = step.error ?? result?.wrong.join(', ');
  return (
    <li aria-label={result?.title}>
      <Fold
        label={
          <span className={styles.alikeText}>
            <span>{result?.title}</span>
            <span className={styles.muted}>
              {[result?.decision && (result.decision.ask ? 'It asked' : placeText(result.decision)), wrong, step.ms !== undefined && seconds(step.ms)].filter(Boolean).join(' · ')}
            </span>
          </span>
        }
      >
        {payment && (
          <p>
            {payment.currency && payment.currency !== 'INR' ? `${payment.currency} ${payment.amount}` : rupees(payment.amount)} {payment.moneyIn ? 'from' : 'to'}{' '}
            {payment.merchant}, {dayText(payment.day)}
            {payment.paidBy ? `, paid by ${payment.paidBy}` : ''}
          </p>
        )}
        {result && <SituationFacts situation={result.situation} />}
        {result?.decision && <DecisionView decision={result.decision} />}
        <TryCalls calls={step.calls} />
      </Fold>
    </li>
  );
}

/** The made-up cases: what went wrong first, the rest folded away. */
export function CaseResults({ steps, running }: { steps: CaseStep[]; running: boolean }) {
  const done = steps.filter((step) => step.state !== 'running');
  const groups = [
    { title: 'Failed', icon: <WarningCircle size={18} className={styles.bad} />, rows: done.filter((step) => step.state === 'failed') },
    { title: 'Wrong', icon: <XCircle size={18} className={styles.bad} />, rows: done.filter((step) => step.state === 'done' && !step.output?.right) },
    { title: 'Right', icon: <CheckCircle size={18} className={styles.good} />, rows: done.filter((step) => step.output?.right) },
  ].filter(({ rows }) => rows.length > 0);
  return (
    <>
      {running && <p role="status">{done.length} of 20 done. Each one is a call to the model, so this can take a while.</p>}
      {groups.map(({ title, icon, rows }) => (
        <section key={title} className={styles.caseGroup} aria-label={title}>
          <h4>
            {icon} {title} <span className={styles.muted}>{rows.length}</span>
          </h4>
          <ul className={styles.items}>
            {rows.map((step) => (
              <CaseRow key={step.step} step={step} />
            ))}
          </ul>
        </section>
      ))}
    </>
  );
}

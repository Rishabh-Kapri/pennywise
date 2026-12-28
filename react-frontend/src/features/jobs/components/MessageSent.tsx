import { useState } from 'react';
import { CaretDown, CaretRight } from '@phosphor-icons/react';
import { Button } from '@/components/common';
import { filterText, nothingSentText, requestParts, splitHidden, type SentRequest } from '../sentRequest';
import type { JobDetail } from '../types/job.types';
import styles from './MessageSent.module.css';

function SentText({ text }: { text: string }) {
  return (
    <div className={styles.text}>
      {splitHidden(text).map((piece, index) => (piece.hidden ? <mark key={index}>{piece.text}</mark> : piece.text))}
    </div>
  );
}

function OtherPart({ title, text }: { title: string; text: string }) {
  const [open, setOpen] = useState(false);
  return (
    <div>
      <Button variant="ghost" size="sm" aria-expanded={open} onClick={() => setOpen(!open)}>
        {open ? <CaretDown size={14} /> : <CaretRight size={14} />}
        {open ? 'Hide' : 'Show'} {title}
      </Button>
      {open && <SentText text={text} />}
    </div>
  );
}

function Sent({ request }: { request: SentRequest }) {
  const { message, others } = requestParts(request);
  return (
    <section className={styles.side}>
      <header>
        <h5>Sent to {request.model}</h5>
        <p>
          {request.cloud ? 'A cloud model' : 'On your server'}
          {request.status !== 'ok' && ' · The call failed'}
        </p>
      </header>
      <p className={styles.note}>{filterText(request)}</p>
      {message && <SentText text={message} />}
      {others.map((part, index) => (
        <OtherPart key={index} {...part} />
      ))}
    </section>
  );
}

/** The bank message beside what each model call of this step was really given. */
export function MessageSent({ detail }: { detail: JobDetail }) {
  const { message, sent = [] } = detail;
  if (!message) return null;
  return (
    <div className={styles.compare}>
      <section className={styles.side}>
        <header>
          <h5>Original message</h5>
          <p>{[message.subject, message.sender].filter(Boolean).join(' · ') || 'As it arrived'}</p>
        </header>
        <div className={styles.text}>{message.text}</div>
      </section>
      <div className={styles.requests}>
        {sent.map((request, index) => (
          <Sent key={index} request={request} />
        ))}
        {sent.length === 0 && (
          <section className={styles.side}>
            <header>
              <h5>Sent to a model</h5>
            </header>
            <p className={styles.note}>{nothingSentText(detail.type, detail.usage?.calls ?? 0)}</p>
          </section>
        )}
      </div>
    </div>
  );
}

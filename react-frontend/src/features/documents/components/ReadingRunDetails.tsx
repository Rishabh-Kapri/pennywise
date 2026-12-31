import { callFacts, callPlace, callProblem, callTitle, DETAILS_TITLE, runNote, type ReadingRun } from '../reading';
import styles from './ReadingDetails.module.css';

const askedAt = (at: string) =>
  new Date(at).toLocaleString('en-IN', { day: 'numeric', month: 'short', year: 'numeric', hour: 'numeric', minute: '2-digit' });

/** Which models read a receipt, how long each took and what it used. Folded away. */
export function ReadingRunDetails({ run }: { run: ReadingRun }) {
  const note = runNote(run);
  return (
    <details className={styles.run}>
      <summary>{DETAILS_TITLE}</summary>
      <p className={styles.note}>
        Asked for on {askedAt(run.requestedAt)}
        {note && ` · ${note}`}
      </p>
      <ol className={styles.calls}>
        {run.calls.map((call, index) => (
          <li key={index}>
            <div>{callTitle(call)}</div>
            <div className={styles.model}>
              {call.model} <span className={styles.note}>({callPlace(call)})</span>
            </div>
            <div className={styles.note}>{callFacts(call)}</div>
            {callProblem(call) && <div className={styles.problem}>{callProblem(call)}</div>}
          </li>
        ))}
      </ol>
    </details>
  );
}

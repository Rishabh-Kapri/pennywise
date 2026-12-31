import { useEffect, useState, type FormEvent } from 'react';
import { Button, Input, InputField, Segmented, Select, Textarea } from '@/components/common';
import { fetchAIModels, fetchAIProviders } from '@/features/onboarding/api';
import { usableModels, type AIModel } from '@/features/onboarding/types';
import { KIND_NOTES, KINDS, parseItems, PICKS, type TryKind } from './tryOut';
import { TrySteps } from './TrySteps';
import { useTry, type TryRequest } from './useTry';
import styles from './TryItOut.module.css';

const MAX_FILES_MB = 10;

const base64 = (file: File) =>
  new Promise<string>((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result).split(',')[1] ?? '');
    reader.onerror = () => reject(reader.error);
    reader.readAsDataURL(file);
  });

const short = (text: string) => (text.length > 60 ? `${text.slice(0, 60)}…` : text);

/** Runs something made up through the real steps and shows what each one did. Saves nothing. */
export function TryItOut() {
  const { runs, start, stop, running } = useTry();
  const [kind, setKind] = useState<TryKind>('message');
  const [source, setSource] = useState<'sms' | 'email'>('sms');
  const [subject, setSubject] = useState('');
  const [text, setText] = useState('');
  const [words, setWords] = useState('');
  const [shop, setShop] = useState('');
  const [lines, setLines] = useState('');
  const [files, setFiles] = useState<File[]>([]);
  const [problem, setProblem] = useState('');
  const [models, setModels] = useState<AIModel[]>([]);
  const [modelsFailed, setModelsFailed] = useState(false);
  const [picked, setPicked] = useState<Record<string, string>>({});

  useEffect(() => {
    let current = true;
    Promise.all([fetchAIProviders(), fetchAIModels()])
      .then(([providers, all]) => current && setModels(usableModels(providers ?? [], all ?? [])))
      .catch(() => current && setModelsFailed(true));
    return () => {
      current = false;
    };
  }, []);

  const picks = PICKS[kind].filter(({ step }) => step !== 'read' || files.length > 0);

  const request = async (): Promise<[TryRequest, string] | string> => {
    const base = { kind, models: Object.fromEntries(picks.flatMap(({ step }) => (picked[step] ? [[step, picked[step]]] : []))) };
    if (kind === 'message') {
      if (!text.trim()) return 'Paste a bank message first.';
      return [{ ...base, source, text, ...(source === 'email' ? { subject } : {}) }, short(text.trim())];
    }
    if (kind === 'words') {
      if (!words.trim()) return 'Type a few words first.';
      return [{ ...base, text: words }, short(words.trim())];
    }
    if (files.length > 0) {
      if (files.reduce((sum, file) => sum + file.size, 0) > MAX_FILES_MB * 1024 * 1024) return `Those files are over ${MAX_FILES_MB} MB together.`;
      return [{ ...base, files: await Promise.all(files.map(base64)) }, files.map((file) => file.name).join(', ')];
    }
    const { items, problem: wrong } = parseItems(lines);
    if (wrong) return wrong;
    if (items.length === 0) return 'Type an item and its price, or choose a picture.';
    return [{ ...base, shop, items }, short(items.map((item) => item.name).join(', '))];
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const next = await request().catch(() => "That file couldn't be read.");
    if (typeof next === 'string') return setProblem(next);
    setProblem('');
    const names = picks.flatMap(({ step }) => models.find((m) => m.id === picked[step])?.slug ?? []);
    void start(next[0], next[1], [...new Set(names)]);
  };

  return (
    <div className={styles.page}>
      <p className={styles.muted}>
        See how Pennywise decides, step by step, with the models you pick. Nothing you try is saved, learned or added to Jobs.
        Calls to paid models still cost money.
      </p>
      <form className={styles.form} onSubmit={(event) => void submit(event)} aria-label="Try it out">
        <Segmented label="What to try" options={KINDS} value={kind} onChange={setKind} />
        <p className={styles.muted}>{KIND_NOTES[kind]}</p>

        {kind === 'message' && (
          <>
            <Segmented
              label="Where it came from"
              options={[
                { value: 'sms', label: 'SMS' },
                { value: 'email', label: 'Email' },
              ]}
              value={source}
              onChange={setSource}
            />
            {source === 'email' && <InputField label="Subject" value={subject} maxLength={300} onChange={(e) => setSubject(e.target.value)} />}
            <Textarea
              aria-label="Message"
              rows={5}
              maxLength={8000}
              placeholder="Paste a bank message, or make one up"
              value={text}
              onChange={(e) => setText(e.target.value)}
            />
          </>
        )}
        {kind === 'receipt' && (
          <>
            <label className={styles.file}>
              <span>Photo or PDF</span>
              <input type="file" accept="image/jpeg,image/png,image/webp,application/pdf" multiple onChange={(e) => setFiles([...(e.target.files ?? [])].slice(0, 4))} />
            </label>
            {files.length === 0 && (
              <>
                <InputField label="Shop (optional)" value={shop} maxLength={100} onChange={(e) => setShop(e.target.value)} />
                <Textarea
                  aria-label="Items"
                  rows={5}
                  placeholder={'Or type the items, one on each line:\nTBL LAMP LED WARM 499\nyoga mat 850'}
                  value={lines}
                  onChange={(e) => setLines(e.target.value)}
                />
              </>
            )}
          </>
        )}
        {kind === 'words' && (
          <Input aria-label="Words" maxLength={200} placeholder="desk lamp" value={words} onChange={(e) => setWords(e.target.value)} />
        )}

        <div className={styles.models}>
          {picks.map(({ step, label, kinds }) => {
            const fits = models.filter((m) => kinds.includes(m.kind));
            return (
              <label key={step}>
                <span>{label}</span>
                <Select value={picked[step] ?? ''} onChange={(e) => setPicked({ ...picked, [step]: e.target.value })}>
                  <option value="">Your usual model</option>
                  {fits.map((m) => (
                    <option key={m.id} value={m.id}>
                      {m.slug}
                    </option>
                  ))}
                </Select>
              </label>
            );
          })}
        </div>
        {modelsFailed && <p className={styles.muted}>Couldn't load your models, so only the usual ones can be used.</p>}
        {problem && <p role="alert">{problem}</p>}
        <div className={styles.actions}>
          <Button type="submit" variant="primary" disabled={running}>
            {running ? 'Trying…' : 'Try it'}
          </Button>
          {running && (
            <Button variant="ghost" onClick={stop}>
              Stop
            </Button>
          )}
        </div>
      </form>

      {runs.map((run, index) => (
        <details key={run.id} className={styles.run} open={index === 0 || undefined}>
          <summary>
            <span className={styles.runTitle}>{run.title}</span>
            <span className={styles.muted}>{run.models.join(', ') || 'Your usual models'}</span>
          </summary>
          <TrySteps steps={run.steps} />
          {run.error && <p role="alert">{run.error}</p>}
        </details>
      ))}
    </div>
  );
}

import { useEffect, useState, type FormEvent } from 'react';
import { Button, Input, InputField, Segmented, Select, Textarea } from '@/components/common';
import { fetchAIModels, fetchAIProviders } from '@/features/onboarding/api';
import { inCloud } from '@/features/onboarding/modelPrivacy';
import { usableModels, type AIModel } from '@/features/onboarding/types';
import { ModelPicks } from './ModelPicks';
import { KIND_NOTES, KINDS, modelOptions, parseItems, PICKS, scoreText, type FileKind, type PickDef, type TryKind } from './tryOut';
import { TrySteps } from './TrySteps';
import { useTry, type Pick, type TryRequest, type TryRun } from './useTry';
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

const tooLarge = (files: File[]) => files.reduce((sum, file) => sum + file.size, 0) > MAX_FILES_MB * 1024 * 1024;

const isPdf = (file: File) => file.type === 'application/pdf' || /\.pdf$/i.test(file.name);

const isCsv = (file: File) => file.type === 'text/csv' || /\.csv$/i.test(file.name);

/** What a finished run of a file can be read as instead. */
function otherKinds({ request, steps, running }: TryRun): FileKind[] {
  if (running || !request.files?.length) return [];
  const said = request.as ?? steps.flatMap((s) => (s.step === 'identify' && s.output ? [s.output.kind] : []))[0];
  if (request.kind === 'message') return steps.some((s) => s.step === 'statement.extract') ? [] : ['statement'];
  return (['statement', 'receipt'] as const).filter((kind) => kind !== said);
}

/** How well a run did where the right answer is known, to compare models by. */
function scoreNote({ request, steps }: TryRun): string {
  if (request.bankCsv) return steps.flatMap((step) => (step.step === 'end' && step.output && 'compared' in step.output && step.output.compared ? [scoreText(step.output.compared)] : []))[0] ?? '';
  if (request.kind !== 'cases') return '';
  const end = steps.flatMap((step) => (step.step === 'end' && step.output && 'cases' in step.output ? [step.output] : []))[0];
  return [end && `${end.right} of ${end.cases} right`, request.full ? '' : 'blanks on for cloud models'].filter(Boolean).join(' · ');
}

/** Runs something made up through the real steps and shows what each one did. Saves nothing. */
export function TryItOut() {
  const { runs, start, stop, running } = useTry();
  const [kind, setKind] = useState<TryKind>('message');
  const [source, setSource] = useState<'sms' | 'email'>('sms');
  const [subject, setSubject] = useState('');
  const [text, setText] = useState('');
  const [attached, setAttached] = useState<File>();
  const [words, setWords] = useState('');
  const [shop, setShop] = useState('');
  const [lines, setLines] = useState('');
  const [chosenFiles, setChosenFiles] = useState<File[]>([]);
  const [bankCsv, setBankCsv] = useState<File>();
  const [as, setAs] = useState<FileKind | ''>('');
  const [password, setPassword] = useState('');
  const [problem, setProblem] = useState('');
  const [models, setModels] = useState<AIModel[]>([]);
  const [modelsFailed, setModelsFailed] = useState(false);
  const [picked, setPicked] = useState<Record<string, string>>({});
  const [agent, setAgent] = useState(false);
  const [events, setEvents] = useState('');
  const [place, setPlace] = useState('');
  const [full, setFull] = useState(true);
  const [showAll, setShowAll] = useState(false);

  useEffect(() => {
    let current = true;
    Promise.all([fetchAIProviders(), fetchAIModels()])
      .then(([providers, all]) => current && setModels(usableModels(providers ?? [], all ?? [])))
      .catch(() => current && setModelsFailed(true));
    return () => {
      current = false;
    };
  }, []);

  // A CSV chosen together with the PDF is there to compare with.
  const beside = chosenFiles.some(isPdf) ? chosenFiles.find(isCsv) : undefined;
  const files = chosenFiles.filter((file) => file !== beside);
  const comparable = kind === 'file' && as !== 'receipt' && files.length === 1 && isPdf(files[0]);
  const csv = comparable ? (beside ?? bankCsv) : undefined;

  const emailed = kind === 'message' && source === 'email' ? attached : undefined;
  const picks: PickDef[] =
    kind === 'words'
      ? PICKS.words
      : kind === 'cases'
        ? PICKS.decide
      : kind === 'message'
        ? [...PICKS.message.filter(({ step }) => !agent || step !== 'predict'), ...(agent ? PICKS.decide : []), ...(emailed ? PICKS.statement : [])]
        : files.length === 0
          ? PICKS.typed
          : [...(as ? [] : PICKS.identify), ...(as === 'receipt' ? [] : PICKS.statement), ...(as === 'statement' ? [] : PICKS.receipt)];
  const locks = emailed || (kind === 'file' && as !== 'receipt' && files.some(isPdf));

  // The test cases have their own choice, and words only go to an embedding model.
  const canShowAll = (kind === 'message' || kind === 'file') && models.some((m) => inCloud(m) && m.kind !== 'embedding');
  const shownAll = canShowAll && showAll;

  const chosen = (): Record<string, Pick> =>
    Object.fromEntries(
      picks.flatMap((pick) => {
        const { step } = pick;
        // A pick that is no longer offered shows as the usual model.
        const value = modelOptions(pick, models, shownAll).find((option) => option.value === picked[step])?.value ?? '';
        const [model, adapter] = value.split('/');
        return model ? [[step, { model, ...(adapter ? { adapter } : {}) }]] : [];
      }),
    );

  const request = async (): Promise<[TryRequest, string] | string> => {
    const base = { models: chosen(), ...(shownAll ? { full: true } : {}), ...(locks && password ? { password } : {}) };
    if (kind === 'message') {
      if (!text.trim()) return 'Paste a bank message first.';
      if (emailed && tooLarge([emailed])) return `That file is over ${MAX_FILES_MB} MB.`;
      const email = source === 'email' ? { subject, ...(emailed ? { files: [await base64(emailed)] } : {}) } : {};
      const life = agent ? { agent, events: events.split('\n').map((line) => line.trim()).filter(Boolean), place } : {};
      return [{ ...base, kind, source, text, ...email, ...life }, short(text.trim())];
    }
    if (kind === 'cases') return [{ ...base, kind, full }, '20 made-up cases'];
    if (kind === 'words') {
      if (!words.trim()) return 'Type a few words first.';
      return [{ ...base, kind, text: words }, short(words.trim())];
    }
    if (files.length > 0) {
      if (tooLarge(csv ? [...files, csv] : files)) return `Those files are over ${MAX_FILES_MB} MB together.`;
      const extra = { ...(as ? { as } : {}), ...(csv ? { bankCsv: await base64(csv) } : {}) };
      return [{ ...base, kind, files: await Promise.all(files.map(base64)), ...extra }, files.map((file) => file.name).join(', ')];
    }
    const { items, problem: wrong } = parseItems(lines);
    if (wrong) return wrong;
    if (items.length === 0) return 'Choose a file, or type an item and its price.';
    return [{ ...base, kind: 'receipt', shop, items }, short(items.map((item) => item.name).join(', '))];
  };

  const slugs = (used: Record<string, Pick>) => [...new Set(Object.values(used).flatMap(({ model }) => models.find((m) => m.id === model)?.slug ?? []))];

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    const next = await request().catch(() => "That file couldn't be read.");
    if (typeof next === 'string') return setProblem(next);
    setProblem('');
    void start(next[0], next[1], slugs(next[0].models));
  };

  // The person knows better than the model: the same file, read as what they say.
  const readAs = (run: TryRun, right: FileKind) => {
    const { files: same, models: used, password: typed, bankCsv: sameCsv, full: all } = run.request;
    void start({ kind: 'file', files: same, models: used, as: right, ...(all ? { full: all } : {}), ...(typed ? { password: typed } : {}), ...(sameCsv && right === 'statement' ? { bankCsv: sameCsv } : {}) }, run.title, run.models);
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
            {source === 'email' && (
              <label className={styles.file}>
                <span>Its PDF, read when the email is a statement (optional)</span>
                <input type="file" accept="application/pdf" onChange={(e) => setAttached(e.target.files?.[0])} />
              </label>
            )}
            <Segmented
              label="How to choose the category"
              options={[
                { value: 'today', label: 'Choose it as today' },
                { value: 'agent', label: "Weigh what's going on" },
              ]}
              value={agent ? 'agent' : 'today'}
              onChange={(value) => setAgent(value === 'agent')}
            />
            {agent && (
              <>
                <label className={styles.file}>
                  <span>What's going on in your life, one on each line. The day comes before the month.</span>
                  <Textarea
                    aria-label="What's going on"
                    rows={3}
                    placeholder={'trip to japan 10/12 to 22/12 2026\nmy sister’s wedding, preparing until 14 february 2027'}
                    value={events}
                    onChange={(e) => setEvents(e.target.value)}
                  />
                </label>
                <InputField label="Where your phone was (optional)" value={place} maxLength={100} placeholder="Tokyo" onChange={(e) => setPlace(e.target.value)} />
              </>
            )}
          </>
        )}
        {kind === 'file' && (
          <>
            <label className={styles.file}>
              <span>PDF, photo or a bank's CSV</span>
              <input type="file" accept="image/jpeg,image/png,image/webp,application/pdf,text/csv,.csv" multiple onChange={(e) => setChosenFiles([...(e.target.files ?? [])].slice(0, 4))} />
            </label>
            {files.length > 0 && (
              <label className={styles.file}>
                <span>What it is</span>
                <Select value={as} onChange={(e) => setAs(e.target.value as FileKind | '')}>
                  <option value="">Let a model say</option>
                  <option value="statement">A bank or card statement</option>
                  <option value="receipt">A receipt or bill</option>
                </Select>
              </label>
            )}
            {comparable && !beside && (
              <label className={styles.file}>
                <span>The same statement as the bank's CSV, to compare with (optional)</span>
                <input type="file" accept="text/csv,.csv" onChange={(e) => setBankCsv(e.target.files?.[0])} />
              </label>
            )}
            {csv && <p className={styles.muted}>What is read from {files[0].name} will be compared with {csv.name}, row by row.</p>}
            {files.length === 0 && (
              <>
                <InputField label="Shop (optional)" value={shop} maxLength={100} onChange={(e) => setShop(e.target.value)} />
                <Textarea
                  aria-label="Items"
                  rows={5}
                  placeholder={'Or type a receipt’s items, one on each line:\nTBL LAMP LED WARM 499\nyoga mat 850'}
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

        {kind === 'cases' && (
          <label className={styles.check}>
            <input type="checkbox" checked={full} onChange={(e) => setFull(e.target.checked)} />
            <span>
              Show a cloud model everything
              <span className={styles.muted}>These people don’t exist. Untick it to see how one does with names and places blanked out, as in your real payments. A model on your own server always sees everything.</span>
            </span>
          </label>
        )}
        {locks && (
          <InputField
            label="PDF password (optional)"
            type="password"
            autoComplete="off"
            value={password}
            hint="The passwords saved on your accounts are tried too. This one isn't saved."
            onChange={(e) => setPassword(e.target.value)}
          />
        )}
        {canShowAll && (
          <label className={styles.check}>
            <input type="checkbox" checked={showAll} onChange={(e) => setShowAll(e.target.checked)} />
            <span>
              Let the cloud models I pick see everything
              <span className={styles.muted}>
                They get what a model on your own server gets: names, your home address and anything else in it, and your earlier payees and categories.
                Only account numbers, phone numbers, email and UPI addresses in text are hidden. Nothing in a picture is. It can't be taken back once sent.
              </span>
              <span className={styles.muted}>This is only for what you try here. Steps left on your usual model keep to its privacy settings.</span>
            </span>
          </label>
        )}
        <ModelPicks showAll={shownAll} picks={picks} models={models} picked={picked} onPick={(step, value) => setPicked({ ...picked, [step]: value })} />
        {picks.some((pick) => pick.ways) && (
          <p className={styles.muted}>Text reads what is stored in the PDF. Pictures looks at the pages, which a scan needs.</p>
        )}
        {modelsFailed && <p className={styles.muted}>Couldn't load your models, so only the usual ones can be used.</p>}
        {problem && <p role="alert">{problem}</p>}
        <div className={styles.actions}>
          <Button type="submit" variant="primary" disabled={running}>
            {running ? 'Trying…' : kind === 'cases' ? 'Run the 20 cases' : 'Try it'}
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
            <span className={styles.muted}>{[run.models.join(', ') || 'Your usual models', run.request.full && run.request.kind !== 'cases' ? 'cloud models saw everything' : '', scoreNote(run)].filter(Boolean).join(' · ')}</span>
          </summary>
          <TrySteps steps={run.steps} running={run.running} />
          {run.error && <p role="alert">{run.error}</p>}
          {otherKinds(run).length > 0 && (
            <div className={styles.actions}>
              {otherKinds(run).map((right) => (
                <Button key={right} size="sm" disabled={running} onClick={() => readAs(run, right)}>
                  {right === 'statement' ? 'Read it as a statement' : 'Read it as a receipt'}
                </Button>
              ))}
            </div>
          )}
        </details>
      ))}
    </div>
  );
}

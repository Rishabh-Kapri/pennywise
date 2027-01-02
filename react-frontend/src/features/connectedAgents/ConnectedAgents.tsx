import { Plugs, TerminalWindow, LinkBreak, ShieldCheck } from '@phosphor-icons/react';
import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { useAppSelector } from '@/app/hooks';
import { selectSelectedBudget } from '@/features/budget/store/budgetSlice';
import { Button, Field, Input, Segmented, Select } from '@/components/common';
import { config } from '@/config/env';
import { errorMessage, toast } from '@/utils';
import { AGENT_PRIVACY, agentsApi, connectCommands, type AgentConnection, type AgentPrivacy } from './agents';
import styles from './ConnectedAgents.module.css';

const mcpUrl = new URL(`${config.apiBaseUrl}/mcp`, window.location.origin).href;

const formatDate = (iso: string) =>
  new Date(iso).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' });

async function copy(text: string, what: string) {
  try {
    await navigator.clipboard.writeText(text);
    toast.success(`${what} copied`);
  } catch {
    toast.error('Could not copy', { description: 'Select the text and copy it by hand.' });
  }
}

function NewKey({ secret, onDone }: { secret: string; onDone: () => void }) {
  return (
    <section className={styles.panel} aria-label="Finish connecting">
      <div>
        <h3><TerminalWindow size={20} weight="duotone" aria-hidden="true" />Now run one of these in a terminal</h3>
        <p className={styles.muted}>They hold the agent's key. It won't be shown again, so copy it before you leave.</p>
      </div>
      {connectCommands(mcpUrl, secret).map(({ agent, command, note }) => (
        <div key={agent} className={styles.command}>
          <div className={styles.commandHead}>
            <span className={styles.name}>{agent}</span>
            <Button variant="secondary" size="sm" aria-label={`Copy the ${agent} command`} onClick={() => copy(command, 'Command')}>
              Copy
            </Button>
          </div>
          <pre tabIndex={0}>{command}</pre>
          {note && <p className={styles.muted}>{note}</p>}
        </div>
      ))}
      <p className={styles.muted}>
        For another agent that takes an MCP server, use the address {mcpUrl} and send the key as a bearer token.
      </p>
      <div className={styles.actions}>
        <Button variant="secondary" size="sm" onClick={() => copy(secret, 'Key')}>
          Copy only the key
        </Button>
        <Button variant="primary" size="sm" onClick={onDone}>
          Done
        </Button>
      </div>
    </section>
  );
}

function ConnectForm({ onCreated }: { onCreated: (key: string) => void }) {
  const [name, setName] = useState('');
  const [privacy, setPrivacy] = useState<AgentPrivacy>('redacted');
  const [saving, setSaving] = useState(false);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    setSaving(true);
    try {
      const { key } = await agentsApi.create({ name: name.trim(), privacy });
      setName('');
      setPrivacy('redacted');
      onCreated(key);
    } catch (err) {
      toast.error('Could not connect the agent', { description: errorMessage(err, 'Try again.') });
    } finally {
      setSaving(false);
    }
  };

  return (
    <form className={styles.panel} onSubmit={submit} aria-label="Connect an agent">
      <h3><Plugs size={20} weight="duotone" aria-hidden="true" />Connect an agent</h3>
      <Field label="Name">
        {(id) => (
          <Input
            id={id}
            value={name}
            maxLength={60}
            placeholder="Claude Code on my laptop"
            onChange={(event) => setName(event.target.value)}
          />
        )}
      </Field>
      <div className={styles.choice}>
        <span className={styles.name}>What it can see</span>
        <Segmented label="What it can see" options={AGENT_PRIVACY} value={privacy} onChange={setPrivacy} size="md" />
        <p className={styles.muted}>{AGENT_PRIVACY.find((p) => p.value === privacy)?.hint}</p>
      </div>
      <div className={styles.actions}>
        <Button variant="primary" type="submit" disabled={saving || !name.trim()}>
          {saving ? 'Connecting…' : 'Connect'}
        </Button>
      </div>
    </form>
  );
}

function AgentRow({ agent, canEdit, onChanged }: { agent: AgentConnection; canEdit: boolean; onChanged: () => Promise<void> }) {
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);

  const run = async (action: () => Promise<unknown>, failure: string) => {
    setBusy(true);
    try {
      await action();
    } catch (err) {
      toast.error(failure, { description: errorMessage(err, 'Try again.') });
    }
    await onChanged();
    setBusy(false);
  };

  return (
    <li className={styles.row}>
      <span className={styles.rowText}>
        <span className={styles.name}>{agent.name}</span>
        <span className={styles.muted}>
          <ShieldCheck size={16} aria-hidden="true" /> Read only · key ends in {agent.keyHint} ·{' '}
          {agent.lastUsedAt ? `last used ${formatDate(agent.lastUsedAt)}` : 'not used yet'}
        </span>
      </span>
      <span className={styles.actions}>
        {confirming ? (
          <>
            <Button variant="ghost" size="sm" disabled={busy} onClick={() => setConfirming(false)}>
              Keep
            </Button>
            <Button
              variant="dangerGhost"
              size="sm"
              disabled={busy}
              onClick={() => run(() => agentsApi.disconnect(agent.id), 'Could not disconnect the agent')}
            >
              Disconnect for good
            </Button>
          </>
        ) : (
          <>
            <Select
              aria-label={`What ${agent.name} can see`}
              value={agent.privacy}
              disabled={busy || !canEdit}
              onChange={(event) =>
                run(
                  () => agentsApi.update(agent.id, { name: agent.name, privacy: event.target.value as AgentPrivacy }),
                  'Could not change what it can see',
                )
              }
            >
              {AGENT_PRIVACY.map(({ value, label }) => (
                <option key={value} value={value}>
                  {label}
                </option>
              ))}
            </Select>
            <Button variant="ghost" size="sm" disabled={busy} onClick={() => setConfirming(true)}>
              <LinkBreak size={16} /> Disconnect
            </Button>
          </>
        )}
      </span>
    </li>
  );
}

function BudgetAgents({ canConnect, budgetName }: { canConnect: boolean; budgetName: string }) {
  const [agents, setAgents] = useState<AgentConnection[]>();
  const [failed, setFailed] = useState(false);
  const [newKey, setNewKey] = useState('');

  const load = useCallback(
    () =>
      agentsApi
        .list()
        .then((list) => {
          setAgents(list);
          setFailed(false);
        })
        .catch(() => setFailed(true)),
    [],
  );
  useEffect(() => {
    void load();
  }, [load]);

  return (
    <div className={styles.page}>
      <p className={styles.muted}>
        An agent you connect can read {budgetName} and answer questions about it. It can't change anything, and never sees
        your notes, bank messages or documents. What it reads goes to the company that runs the agent.
      </p>
      {failed && (
        <p className={styles.muted} role="alert">
          Could not load your connected agents.{' '}
          <Button variant="ghost" size="sm" onClick={() => void load()}>
            Try again
          </Button>
        </p>
      )}
      {agents && agents.length > 0 && (
        <ul className={styles.list} aria-label="Connected agents">
          {agents.map((agent) => (
            <AgentRow key={agent.id} agent={agent} canEdit={canConnect} onChanged={load} />
          ))}
        </ul>
      )}
      {newKey ? (
        <NewKey secret={newKey} onDone={() => setNewKey('')} />
      ) : canConnect ? (
        <ConnectForm
          onCreated={(key) => {
            setNewKey(key);
            void load();
          }}
        />
      ) : (
        <p className={styles.muted}>You can only view this budget, so you can't connect agents to it.</p>
      )}
    </div>
  );
}

/** Outside agents, such as Claude Code, that may read the selected budget. */
export default function ConnectedAgents() {
  const budget = useAppSelector(selectSelectedBudget);
  // A key belongs to one budget, so nothing carries over when it changes.
  return <BudgetAgents key={budget?.id} canConnect={budget?.role !== 'viewer'} budgetName={budget?.name ?? 'this budget'} />;
}

import { useCallback, useEffect, useState } from 'react';
import { Alert, Share, StyleSheet, View } from 'react-native';
import { useAppSelector } from '../../app/hooks';
import { AppText } from '../../components/AppText';
import { Button } from '../../components/Button';
import { Card } from '../../components/Card';
import { ChoiceChips, ErrorNote, PillButton, TextField } from '../../components/Form';
import { Screen } from '../../components/Screen';
import { Sheet } from '../../components/Sheet';
import { StackHeader } from '../../components/StackHeader';
import { config } from '../../config/env';
import { colors, radii, spacing } from '../../theme';
import { errorMessage } from '../../utils/errors';
import { selectSelectedBudget } from '../budget/store/budgetSlice';
import { AGENT_PRIVACY, agentsApi, connectCommands, type AgentConnection, type AgentPrivacy } from './agents';

const mcpUrl = `${config.apiBaseUrl}/mcp`;

const formatDate = (iso: string) =>
  new Date(iso).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' });

function PrivacyChoice({ value, onChange }: { value: AgentPrivacy; onChange: (value: AgentPrivacy) => void }) {
  return (
    <View style={styles.choice}>
      <AppText weight="medium">What it can see</AppText>
      <ChoiceChips options={AGENT_PRIVACY} value={value} onChange={onChange} />
      <AppText variant="caption" muted>{AGENT_PRIVACY.find((p) => p.value === value)?.hint}</AppText>
    </View>
  );
}

/** The key is shown once, so this sheet closes only with Done. */
function NewKeySheet({ secret, onDone }: { secret: string; onDone: () => void }) {
  const finish = () =>
    Alert.alert('Saved the command?', "The key in it won't be shown again.", [
      { text: 'Go back', style: 'cancel' },
      { text: 'Done', onPress: onDone }
    ]);
  return (
    <Sheet
      visible
      title="Finish on your computer"
      onClose={finish}
      footer={<Button onPress={finish}>Done</Button>}
    >
      <View style={styles.form}>
        <AppText variant="caption" muted>
          Run one of these in a terminal there. They hold the agent's key, so send them only to yourself.
        </AppText>
        {connectCommands(mcpUrl, secret).map(({ agent, command, note }) => (
          <View key={agent} style={styles.choice}>
            <View style={styles.rowTop}>
              <AppText weight="medium" style={styles.grow}>{agent}</AppText>
              <PillButton label="Share" onPress={() => void Share.share({ message: command }).catch(() => undefined)} />
            </View>
            <AppText variant="caption" selectable style={styles.command}>{command}</AppText>
            {note ? <AppText variant="caption" muted>{note}</AppText> : null}
          </View>
        ))}
        <AppText variant="caption" muted>
          For another agent that takes an MCP server, use the address {mcpUrl} and send the key as a bearer token.
        </AppText>
      </View>
    </Sheet>
  );
}

function PrivacySheet({ agent, onSaved, onClose }: { agent: AgentConnection; onSaved: () => void; onClose: () => void }) {
  const [privacy, setPrivacy] = useState(agent.privacy);
  const [saving, setSaving] = useState(false);
  const save = async () => {
    setSaving(true);
    try {
      await agentsApi.update(agent.id, { name: agent.name, privacy });
      onSaved();
    } catch (err) {
      Alert.alert('Could not change what it can see', errorMessage(err, 'Try again.'));
      setSaving(false);
    }
  };
  return (
    <Sheet
      visible
      title={agent.name}
      onClose={onClose}
      footer={<Button disabled={saving} onPress={() => void save()}>{saving ? 'Saving…' : 'Save'}</Button>}
    >
      <PrivacyChoice value={privacy} onChange={setPrivacy} />
    </Sheet>
  );
}

function ConnectForm({ onCreated }: { onCreated: (key: string) => void }) {
  const [name, setName] = useState('');
  const [privacy, setPrivacy] = useState<AgentPrivacy>('redacted');
  const [saving, setSaving] = useState(false);

  const connect = async () => {
    setSaving(true);
    try {
      const { key } = await agentsApi.create({ name: name.trim(), privacy });
      setName('');
      setPrivacy('redacted');
      onCreated(key);
    } catch (err) {
      Alert.alert('Could not connect the agent', errorMessage(err, 'Try again.'));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Card style={styles.form}>
      <TextField label="Name" value={name} onChangeText={setName} maxLength={60} placeholder="Claude Code on my laptop" />
      <PrivacyChoice value={privacy} onChange={setPrivacy} />
      <Button disabled={saving || !name.trim()} onPress={() => void connect()}>
        {saving ? 'Connecting…' : 'Connect an agent'}
      </Button>
    </Card>
  );
}

function BudgetAgents({ canConnect, budgetName }: { canConnect: boolean; budgetName: string }) {
  const [agents, setAgents] = useState<AgentConnection[]>([]);
  const [failed, setFailed] = useState(false);
  const [newKey, setNewKey] = useState('');
  const [editing, setEditing] = useState<AgentConnection>();

  const load = useCallback(async () => {
    try {
      setAgents(await agentsApi.list());
      setFailed(false);
    } catch {
      setFailed(true);
    }
  }, []);
  useEffect(() => {
    void load();
  }, [load]);

  const disconnect = (agent: AgentConnection) =>
    Alert.alert(`Disconnect ${agent.name}?`, 'Its key stops working at once.', [
      { text: 'Keep', style: 'cancel' },
      {
        text: 'Disconnect',
        style: 'destructive',
        onPress: () =>
          void agentsApi
            .disconnect(agent.id)
            .catch((err) => Alert.alert('Could not disconnect the agent', errorMessage(err, 'Try again.')))
            .then(load)
      }
    ]);

  return (
    <>
      <AppText variant="caption" muted>
        An agent you connect can read {budgetName} and answer questions about it. It can't change anything, and never sees
        your notes, bank messages or documents. What it reads goes to the company that runs the agent.
      </AppText>
      {failed ? (
        <>
          <ErrorNote>Could not load your connected agents.</ErrorNote>
          <Button size="sm" onPress={() => void load()}>Try again</Button>
        </>
      ) : null}
      {agents.length > 0 ? (
        <Card style={styles.list}>
          {agents.map((agent, index) => (
            <View key={agent.id} style={[styles.row, index > 0 && styles.divider]}>
              <AppText weight="medium">{agent.name}</AppText>
              <AppText variant="caption" muted>
                Read only · {AGENT_PRIVACY.find((p) => p.value === agent.privacy)?.label} · key ends in {agent.keyHint} ·{' '}
                {agent.lastUsedAt ? `last used ${formatDate(agent.lastUsedAt)}` : 'not used yet'}
              </AppText>
              <View style={styles.rowActions}>
                {canConnect ? <PillButton label="What it can see" onPress={() => setEditing(agent)} /> : null}
                <PillButton label="Disconnect" tone="danger" onPress={() => disconnect(agent)} />
              </View>
            </View>
          ))}
        </Card>
      ) : null}
      {canConnect ? (
        <ConnectForm
          onCreated={(key) => {
            setNewKey(key);
            void load();
          }}
        />
      ) : (
        <AppText variant="caption" muted>You can only view this budget, so you can't connect agents to it.</AppText>
      )}
      {newKey ? <NewKeySheet secret={newKey} onDone={() => setNewKey('')} /> : null}
      {editing ? (
        <PrivacySheet
          agent={editing}
          onClose={() => setEditing(undefined)}
          onSaved={() => {
            setEditing(undefined);
            void load();
          }}
        />
      ) : null}
    </>
  );
}

/** Outside agents, such as Claude Code, that may read the selected budget. */
export function ConnectedAgentsScreen() {
  const budget = useAppSelector(selectSelectedBudget);
  return (
    <Screen style={styles.screen}>
      <StackHeader title="Connected agents" />
      <BudgetAgents key={budget?.id} canConnect={budget?.role !== 'viewer'} budgetName={budget?.name ?? 'this budget'} />
    </Screen>
  );
}

const styles = StyleSheet.create({
  screen: { gap: spacing.xl },
  form: { gap: spacing.lg },
  choice: { gap: spacing.sm },
  list: { paddingVertical: spacing.xs },
  row: { gap: spacing.xs, paddingVertical: spacing.md },
  divider: { borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: colors.border },
  rowTop: { flexDirection: 'row', alignItems: 'center', gap: spacing.md },
  rowActions: { flexDirection: 'row', gap: spacing.sm, marginTop: spacing.xs },
  grow: { flex: 1 },
  command: { padding: spacing.md, borderRadius: radii.md, backgroundColor: colors.surfaceStrong, fontFamily: 'monospace' }
});

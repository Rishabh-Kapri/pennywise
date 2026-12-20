import { useState } from 'react';
import { Alert, ScrollView, View } from 'react-native';
import { AppText } from '../../../components/AppText';
import { Sheet } from '../../../components/Sheet';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { spacing } from '../../../theme';
import { useHistory } from '../useHistory';

export function BudgetHistory({ month, refresh }: { month: string; refresh: () => void }) {
  const [open, setOpen] = useState(false);
  const h = useHistory(refresh, month);
  return (
    <>
      <Button
        size="sm"
        variant="ghost"
        onPress={() => {
          setOpen(true);
          void h.load();
        }}
      >
        History
      </Button>
      <Sheet
        visible={open}
        size="tall"
        title="Budget history"
        onClose={() => setOpen(false)}
        headerRight={
          <Button size="sm" variant="ghost" disabled={h.busy} onPress={() => void h.load()}>
            Refresh
          </Button>
        }
      >
        {h.error ? <AppText tone="danger">{h.error}</AppText> : null}
        <ScrollView contentContainerStyle={{ gap: spacing.md }}>
          {h.plan && (
            <Card>
              <AppText weight="bold">{h.planTitle}</AppText>
              {h.plan.revision > 0 && (
                <Button size="sm" variant="ghost" onPress={h.togglePlan}>
                  {h.showPlan ? 'Hide comparison' : 'Compare assignments'}
                </Button>
              )}
              {h.showPlan &&
                h.planLines.map((line, i) => (
                  <AppText key={i} tabular>
                    {line}
                  </AppText>
                ))}
              {h.plan.canWrite && (
                <Button
                  size="sm"
                  disabled={h.busy}
                  onPress={() =>
                    Alert.alert('Save original plan', 'Use current assignments for ' + month + '?', [
                      { text: 'Cancel', style: 'cancel' },
                      { text: 'Save', onPress: () => void h.savePlan() },
                    ])
                  }
                >
                  {h.plan.revision ? 'Replace original plan' : 'Save original plan'}
                </Button>
              )}
            </Card>
          )}
          {!h.busy && !h.error && !h.items.length && (
            <AppText muted>New assignments, moves and transaction changes will appear here.</AppText>
          )}
          {h.items.map((item) => (
            <Card key={item.id}>
              <AppText weight="bold">{item.title}</AppText>
              <AppText variant="caption" muted>
                {item.detail}
              </AppText>
              {item.lines.map((line, i) => (
                <AppText key={i} tabular>
                  {line}
                </AppText>
              ))}
              {item.reversal ? (
                <View style={{ gap: spacing.sm, marginTop: spacing.md }}>
                  <AppText weight="semibold">After undo</AppText>
                  {item.reversal.map((line, i) => (
                    <AppText key={i} tabular>
                      {line}
                    </AppText>
                  ))}
                  <Button disabled={h.busy} onPress={() => void h.confirm()}>
                    Confirm undo
                  </Button>
                  <Button disabled={h.busy} variant="ghost" onPress={h.cancel}>
                    Cancel
                  </Button>
                </View>
              ) : (
                item.canUndo && (
                  <Button size="sm" variant="secondary" disabled={h.busy} onPress={() => void h.review(item.id)}>
                    Preview undo
                  </Button>
                )
              )}
            </Card>
          ))}
          {h.busy && <AppText muted>Loading…</AppText>}
          {h.more && (
            <Button variant="secondary" disabled={h.busy} onPress={() => void h.load(true)}>
              Older activity
            </Button>
          )}
        </ScrollView>
      </Sheet>
    </>
  );
}

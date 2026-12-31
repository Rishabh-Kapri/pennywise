import { useRef, useState } from 'react';
import { View } from 'react-native';
import { useAppSelector } from '../../../app/hooks';
import { AppText, Caption } from '../../../components/AppText';
import { Button } from '../../../components/Button';
import { Card } from '../../../components/Card';
import { layout } from '../../../components/layout';
import { apiClient } from '../../../utils/api';
import { formatShortDate } from '../../../utils/date';
import { useAlertedAction } from '../../../utils/useAlertedAction';
import { ChoiceRow } from '../../jobs/components/ReviewParts';
import { useJobsChanged } from '../../jobs/hooks/useJobsChanged';
import { useCanEdit } from '../../sharing/useCanEdit';
import { rupees } from '../../transactions/split';
import { boughtText, EMAILED_INTRO, EMAILED_TITLE, type EmailedReceipt } from '../reading';

/** Receipts from email that wait for their payment. Hidden when there are none. */
export function EmailedReceiptsCard({ onAttached }: { onAttached: () => void }) {
  const canEdit = useCanEdit();
  const budgetId = useAppSelector((state) => state.budgets.selectedBudget?.id);
  const [loaded, setLoaded] = useState<{ budgetId?: string; list: EmailedReceipt[] }>({ list: [] });
  const [picked, setPicked] = useState<Record<string, string>>({});
  const { busy, run } = useAlertedAction();
  const request = useRef(0);

  const load = async () => {
    const id = ++request.current;
    const list = await apiClient.get<EmailedReceipt[]>('emailed-receipts').catch(() => null);
    if (list && id === request.current) setLoaded({ budgetId, list }); // else the documents below still work
  };
  useJobsChanged(() => void load(), 'receiptVersion');

  const act = async (work: () => Promise<unknown>, failed: string, done?: () => void) => {
    if (await run(work, failed)) done?.();
    await load();
  };

  const receipts = loaded.budgetId === budgetId ? loaded.list : [];
  if (receipts.length === 0) return null;
  return (
    <Card style={layout.gapLg}>
      <View style={layout.gapXs}>
        <AppText weight="medium">{EMAILED_TITLE}</AppText>
        <Caption>{EMAILED_INTRO}</Caption>
      </View>
      {receipts.map(({ id, shop, date, amount, items, payments }) => {
        const payment = picked[id] ?? payments[0]?.id;
        return (
          <View key={id} style={layout.gapSm}>
            <View>
              <AppText>{`${shop || 'A shop'} · ${rupees(amount)}`}</AppText>
              <Caption>{`${formatShortDate(date)} · ${boughtText(items)}`}</Caption>
            </View>
            {canEdit
              ? payments.map((p, index) => (
                  <ChoiceRow
                    key={p.id}
                    label={`${p.payee || 'No payee'} · ${rupees(p.amount)} · ${formatShortDate(p.date)}`}
                    selected={p.id === payment}
                    divider={index > 0}
                    onPress={() => setPicked({ ...picked, [id]: p.id })}
                  />
                ))
              : null}
            {canEdit ? (
              <View style={layout.rowSm}>
                {payment ? (
                  <Button
                    variant="secondary"
                    size="sm"
                    disabled={busy}
                    onPress={() =>
                      void act(
                        () => apiClient.post(`emailed-receipts/${id}/attach`, { transactionId: payment }),
                        "Couldn't attach the receipt",
                        onAttached
                      )
                    }
                  >
                    Attach
                  </Button>
                ) : null}
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={busy}
                  onPress={() => void act(() => apiClient.delete(`emailed-receipts/${id}`), "Couldn't dismiss the receipt")}
                >
                  Dismiss
                </Button>
              </View>
            ) : null}
          </View>
        );
      })}
    </Card>
  );
}

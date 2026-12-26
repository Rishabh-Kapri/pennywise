import { FlexWidget, TextWidget } from 'react-native-android-widget';
import { formatCurrency } from '../../utils/date';
import { Header, Message, Shell, Spacer, StatusCard } from './chrome';
import { widgetColors as c } from './widgetTheme';
import type { BillsWidgetState, DueRow } from './widgetData';

export const BILLS_WIDGET_NAME = 'Bills';

function Row({ row }: { row: DueRow }) {
  return (
    <FlexWidget
      style={{
        width: 'match_parent',
        flexDirection: 'row',
        justifyContent: 'space-between',
        alignItems: 'center',
        marginTop: 7
      }}
    >
      <FlexWidget style={{ flex: 1, flexDirection: 'column' }}>
        <TextWidget
          text={row.name}
          maxLines={1}
          truncate="END"
          style={{ fontSize: 13, fontWeight: '500', color: c.text }}
        />
        <TextWidget
          text={row.when}
          maxLines={1}
          truncate="END"
          style={{ fontSize: 11, color: row.late ? c.warning : c.muted }}
        />
      </FlexWidget>
      <TextWidget
        text={`${row.estimated ? 'about ' : ''}${formatCurrency(row.amount)}`}
        maxLines={1}
        style={{ fontSize: 13, fontWeight: '500', color: c.text, marginLeft: 8 }}
      />
    </FlexWidget>
  );
}

/** What still has to be paid, soonest first. A tap opens the Bills screen. */
export function BillsWidget({ state }: { state: BillsWidgetState }) {
  if (state.kind !== 'ready') return <StatusCard title="Bills" state={state} />;

  if (state.count === 0) {
    return (
      <Shell target="bills">
        <Header title="Bills" />
        <Message title="Nothing due" body="Bills and card statements show up here" tone={c.success} />
        <Spacer />
      </Shell>
    );
  }

  const more = state.count - state.due.length;
  return (
    <Shell target="bills">
      <Header title="Bills" trailing={`${formatCurrency(state.total)} to pay`} />
      <FlexWidget style={{ width: 'match_parent', flexDirection: 'column' }}>
        {state.due.map((row) => (
          <Row key={row.id} row={row} />
        ))}
      </FlexWidget>
      {more > 0 ? <TextWidget text={`${more} more`} style={{ fontSize: 11, color: c.faint }} /> : <Spacer />}
    </Shell>
  );
}

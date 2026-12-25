import { FlexWidget, SvgWidget, TextWidget } from 'react-native-android-widget';
import { Spacer, tapTo } from './chrome';
import type { WidgetTarget } from './widgetLinks';
import { widgetColors as c } from './widgetTheme';

export const SCAN_BILL_WIDGET_NAME = 'ScanBill';
export const QUICK_ADD_WIDGET_NAME = 'QuickAdd';

/** A lucide icon as SVG text: widgets can't draw React components. */
const icon = (paths: string) =>
  `<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="${c.primary}" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">${paths}</svg>`;

const SCAN_LINE = icon(
  '<path d="M3 7V5a2 2 0 0 1 2-2h2"/><path d="M17 3h2a2 2 0 0 1 2 2v2"/><path d="M21 17v2a2 2 0 0 1-2 2h-2"/><path d="M7 21H5a2 2 0 0 1-2-2v-2"/><path d="M7 12h10"/>'
);
const PLUS = icon('<path d="M5 12h14"/><path d="M12 5v14"/>');

/**
 * One button the size of the widget. It needs no data, so it also works offline.
 * Without a label it fits one cell, which can be as small as 40dp.
 */
function ActionWidget({ svg, label, hint, target }: { svg: string; label?: string; hint: string; target: WidgetTarget }) {
  return (
    <FlexWidget
      {...tapTo(target)}
      accessibilityLabel={hint}
      style={{
        height: 'match_parent',
        width: 'match_parent',
        flexDirection: 'row',
        alignItems: 'center',
        justifyContent: 'center',
        backgroundColor: c.background,
        borderRadius: 24,
        paddingHorizontal: label ? 10 : 0
      }}
    >
      <FlexWidget
        style={{
          width: 34,
          height: 34,
          alignItems: 'center',
          justifyContent: 'center',
          backgroundColor: c.primaryMuted,
          borderRadius: 17
        }}
      >
        <SvgWidget svg={svg} style={{ width: 18, height: 18 }} />
      </FlexWidget>
      {label ? (
        <TextWidget
          text={label}
          maxLines={1}
          truncate="END"
          style={{ fontSize: 14, fontWeight: '500', color: c.text, marginLeft: 8 }}
        />
      ) : (
        <Spacer />
      )}
    </FlexWidget>
  );
}

export const ScanBillWidget = () => (
  <ActionWidget svg={SCAN_LINE} hint="Scan a bill" target="scan-bill" />
);

export const QuickAddWidget = () => (
  <ActionWidget svg={PLUS} label="Quick add" hint="Add a transaction" target="add-transaction" />
);

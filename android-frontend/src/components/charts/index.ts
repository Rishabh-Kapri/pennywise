// Charts for the reports, dashboard and loans. Bars are plain Views; lines and
// rings use react-native-svg, which lucide-react-native already ships in the
// native build. On a phone there is no hover, so a tap selects a column and
// the caller shows that column's numbers under the chart.

export type { ChartColumn, ChartSeries } from './axis';
export { BarChart } from './BarChart';
export { RowBar, StackBar } from './bars';
export { Legend } from './Legend';
export { LineChart } from './LineChart';
export { Ring } from './Ring';
export { Segmented } from './Segmented';
export { Stat } from './Stat';

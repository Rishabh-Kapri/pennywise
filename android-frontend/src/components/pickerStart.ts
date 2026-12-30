/** Rows shown above the current choice when a picker opens on it. */
const CONTEXT_ROWS = 2;

/**
 * The row a picker's list starts at so that the current choice is in view, or
 * undefined for the top. Never one the list can't scroll to: it leaves the rows
 * above that blank, and in a list too short to scroll they can't be reached.
 */
export function pickerStart(heights: readonly number[], selected: number, viewport: number): number | undefined {
  const total = heights.reduce((sum, height) => sum + height, 0);
  let start = 0;
  let offset = 0;
  while (start < selected - CONTEXT_ROWS && offset + heights[start] <= total - viewport) {
    offset += heights[start];
    start += 1;
  }
  return start || undefined;
}

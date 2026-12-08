import { test } from "node:test";
import assert from "node:assert/strict";
import { buildHeatmap, describeDay } from "./activity.ts";

// 2025-12-07 is a Sunday and 2026-12-08 a Tuesday: 53 columns.
const range = { from: "2025-12-07", to: "2026-12-08" };

test("buildHeatmap lays out 53 Sunday-first weeks ending today", () => {
  const { weeks } = buildHeatmap({ ...range, days: [] });
  assert.equal(weeks.length, 53);
  assert.ok(weeks.every((week) => week.length === 7));
  assert.equal(weeks[0][0].date, "2025-12-07");
  // Today is the Tuesday of the last column; the rest of that week is empty.
  assert.equal(weeks[52][2].date, "2026-12-08");
  assert.deepEqual(weeks[52].slice(3), [null, null, null, null]);
});

test("buildHeatmap levels days by quarters of the busiest day", () => {
  const days = [
    { date: "2026-12-01", libraries: 8, problems: 0, acs: 0 },
    { date: "2026-12-02", libraries: 0, problems: 1, acs: 0 },
    { date: "2026-12-03", libraries: 1, problems: 1, acs: 2 },
    { date: "2026-12-04", libraries: 0, problems: 0, acs: 5 },
  ];
  const { weeks, total } = buildHeatmap({ ...range, days });
  const cells = new Map(weeks.flat().filter(Boolean).map((cell) => [cell.date, cell]));
  assert.equal(cells.get("2026-12-01").level, 4);
  assert.equal(cells.get("2026-12-02").level, 1);
  assert.equal(cells.get("2026-12-03").level, 2);
  assert.equal(cells.get("2026-12-04").level, 3);
  assert.equal(cells.get("2026-12-05").level, 0);
  assert.equal(total, 18);
});

test("buildHeatmap labels each month once, where it starts", () => {
  const { months } = buildHeatmap({ ...range, days: [] });
  assert.deepEqual(
    months.map((month) => month.label),
    ["12月", "1月", "2月", "3月", "4月", "5月", "6月", "7月", "8月", "9月", "10月", "11月", "12月"],
  );
  assert.equal(months[0].column, 0);
  // 2026-01-01 is a Thursday in the fourth column.
  assert.deepEqual(months[1], { column: 3, label: "1月" });
});

test("describeDay lists only the kinds that happened", () => {
  const cell = { date: "2026-12-08", libraries: 2, problems: 0, acs: 3, total: 5, level: 4 };
  assert.equal(describeDay(cell), "2026-12-08: Library 2・AC 3");
  assert.equal(describeDay({ ...cell, libraries: 0, acs: 0, total: 0, level: 0 }), "2026-12-08: 活動なし");
});

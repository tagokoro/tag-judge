// The profile's activity heatmap as a grid, GitHub style: one column per
// week (Sunday on top), a color level per day. Pure, with type-only
// imports, so node:test can load it directly. Dates are "YYYY-MM-DD" in
// Japan time, as the API sends them; they are handled as UTC calendar days
// so the viewer's own time zone never shifts them.

import type { ActivityDay, UserActivity } from "./types";

export interface HeatCell {
  date: string;
  libraries: number;
  problems: number;
  acs: number;
  total: number;
  /** 0 for no activity, then 1-4 by quarters of the busiest day. */
  level: 0 | 1 | 2 | 3 | 4;
}

export interface Heatmap {
  /** Columns of 7 days, Sunday first; days after `to` are null. */
  weeks: (HeatCell | null)[][];
  /** The column where each month starts, for the labels above the grid. */
  months: { column: number; label: string }[];
  total: number;
}

const DAY_MS = 24 * 60 * 60 * 1000;

function parseDate(date: string): number {
  const [year, month, day] = date.split("-").map(Number);
  return Date.UTC(year, month - 1, day);
}

function formatDate(time: number): string {
  return new Date(time).toISOString().slice(0, 10);
}

export function totalOf(day: Pick<ActivityDay, "libraries" | "problems" | "acs">): number {
  return day.libraries + day.problems + day.acs;
}

export function buildHeatmap({ from, to, days }: UserActivity): Heatmap {
  const byDate = new Map(days.map((day) => [day.date, day]));
  const max = Math.max(0, ...days.map(totalOf));
  const start = parseDate(from);
  const end = parseDate(to);
  const weeks: (HeatCell | null)[][] = [];
  const months: Heatmap["months"] = [];
  let total = 0;

  for (let time = start, index = 0; time <= end || index % 7 !== 0; time += DAY_MS, index++) {
    if (index % 7 === 0) {
      weeks.push([]);
    }
    const column = weeks[weeks.length - 1];
    if (time > end) {
      column.push(null);
      continue;
    }
    const date = formatDate(time);
    const day = byDate.get(date);
    const cell: HeatCell = {
      date,
      libraries: day?.libraries ?? 0,
      problems: day?.problems ?? 0,
      acs: day?.acs ?? 0,
      total: 0,
      level: 0,
    };
    cell.total = totalOf(cell);
    cell.level = cell.total === 0 ? 0 : (Math.min(4, Math.max(1, Math.ceil((cell.total / max) * 4))) as HeatCell["level"]);
    total += cell.total;
    column.push(cell);

    // Label a month in the column of its 1st, or the first column if the
    // range starts mid-month and that month still has a week in view.
    const dayOfMonth = new Date(time).getUTCDate();
    if (dayOfMonth === 1 || (index === 0 && dayOfMonth <= 24)) {
      months.push({ column: weeks.length - 1, label: `${new Date(time).getUTCMonth() + 1}月` });
    }
  }
  return { weeks, months, total };
}

/** A day's breakdown for its tooltip, e.g. "2026-12-08: Library 2・問題 1・AC 3". */
export function describeDay(cell: HeatCell): string {
  if (cell.total === 0) {
    return `${cell.date}: 活動なし`;
  }
  const parts = [
    cell.libraries > 0 ? `Library ${cell.libraries}` : null,
    cell.problems > 0 ? `問題 ${cell.problems}` : null,
    cell.acs > 0 ? `AC ${cell.acs}` : null,
  ].filter(Boolean);
  return `${cell.date}: ${parts.join("・")}`;
}

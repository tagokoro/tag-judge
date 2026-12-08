"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { buildHeatmap, describeDay, type HeatCell } from "@/lib/activity";
import type { UserActivity } from "@/lib/types";

const WEEKDAY_LABELS = ["", "月", "", "水", "", "金", ""];

/**
 * A year of activity as GitHub-style squares: a column per week, darker for
 * busier days. Hovering or tapping a day shows its breakdown below. The grid
 * itself is one image to screen readers, summed up in its label; the
 * breakdown line is announced as it changes.
 */
export function ActivityHeatmap({ activity }: { activity: UserActivity }) {
  const heatmap = useMemo(() => buildHeatmap(activity), [activity]);
  const [selected, setSelected] = useState<HeatCell | null>(null);
  const scrollRef = useRef<HTMLDivElement>(null);

  // On a narrow screen the grid scrolls; start at the latest weeks.
  useEffect(() => {
    const scroller = scrollRef.current;
    if (scroller) {
      scroller.scrollLeft = scroller.scrollWidth;
    }
  }, [heatmap]);

  const summary = `過去 1 年で ${heatmap.total} 件の活動`;
  return (
    <div className="heatmap">
      <p className="heatmap-summary">{summary}</p>
      <div className="heatmap-scroll" ref={scrollRef}>
        <div className="heatmap-body" role="img" aria-label={`${summary}（Library のコード、作った問題、AC した問題）`}>
          <div className="heatmap-months" aria-hidden="true" style={{ gridTemplateColumns: `repeat(${heatmap.weeks.length}, var(--heat-cell))` }}>
            {heatmap.months.map((month) => (
              <span key={`${month.column}-${month.label}`} style={{ gridColumn: month.column + 1 }}>
                {month.label}
              </span>
            ))}
          </div>
          <div className="heatmap-grid" aria-hidden="true">
            <div className="heatmap-weekdays">
              {WEEKDAY_LABELS.map((label, index) => (
                <span key={index}>{label}</span>
              ))}
            </div>
            {heatmap.weeks.map((week, column) => (
              <div className="heatmap-week" key={column}>
                {week.map((cell, row) =>
                  cell ? (
                    <span
                      key={cell.date}
                      className="heat-cell"
                      data-level={cell.level}
                      title={describeDay(cell)}
                      onMouseEnter={() => setSelected(cell)}
                      onClick={() => setSelected(cell)}
                    />
                  ) : (
                    <span key={`empty-${row}`} className="heat-cell heat-cell-empty" />
                  ),
                )}
              </div>
            ))}
          </div>
        </div>
      </div>
      <div className="heatmap-foot">
        <p className="heatmap-detail" aria-live="polite">
          {selected ? describeDay(selected) : "マスに合わせると、その日の内訳が出ます。"}
        </p>
        <div className="heatmap-legend" aria-hidden="true">
          少ない
          {[0, 1, 2, 3, 4].map((level) => (
            <span key={level} className="heat-cell" data-level={level} />
          ))}
          多い
        </div>
      </div>
    </div>
  );
}

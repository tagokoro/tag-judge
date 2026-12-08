-- name: ListUserActivityDays :many
-- One row per Tokyo calendar day with any activity since `since`: the code
-- the user uploaded to their libraries, the problems they created, and the
-- problems they solved that day (one per problem however many ACs).
-- include_private is for the user themself; everyone else counts public
-- libraries and problems and public submissions only.
WITH events AS (
    SELECT (lv.created_at AT TIME ZONE 'Asia/Tokyo')::date AS day,
           count(*)::int AS libraries, 0 AS problems, 0 AS acs
    FROM library_versions lv
    JOIN libraries l ON l.id = lv.library_id
    WHERE lv.created_by = ((sqlc.arg(user_id)::text)::uuid)
      AND lv.created_at >= sqlc.arg(since)::timestamptz
      AND (sqlc.arg(include_private)::boolean OR l.visibility = 'public')
    GROUP BY 1
    UNION ALL
    SELECT (p.created_at AT TIME ZONE 'Asia/Tokyo')::date,
           0, count(*)::int, 0
    FROM problems p
    WHERE p.created_by = ((sqlc.arg(user_id)::text)::uuid)
      AND p.created_at >= sqlc.arg(since)::timestamptz
      AND (sqlc.arg(include_private)::boolean OR p.visibility = 'public')
    GROUP BY 1
    UNION ALL
    SELECT (s.created_at AT TIME ZONE 'Asia/Tokyo')::date,
           0, 0, count(DISTINCT s.problem_id)::int
    FROM submissions s
    WHERE s.user_id = ((sqlc.arg(user_id)::text)::uuid)
      AND s.status = 'ac'
      AND s.created_at >= sqlc.arg(since)::timestamptz
      AND (sqlc.arg(include_private)::boolean OR s.is_public)
    GROUP BY 1
)
SELECT day::date AS day,
       sum(libraries)::int AS libraries,
       sum(problems)::int AS problems,
       sum(acs)::int AS acs
FROM events
GROUP BY day
ORDER BY day;

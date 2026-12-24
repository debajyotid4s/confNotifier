// Bookmark-target queries: the child-table join and its wide-column
// fallback. Split out of internal_bookmarks.go so each file stays small.
package api

const bookmarkTargetsSQL = `
    WITH candidate AS (
        SELECT dt.fcm_token, dt.user_id, c.id AS conference_id, c.title,
               dl.dl_type, dl.deadline_date,
               CASE
                 WHEN dl.previous_date IS NOT NULL
                  AND dl.previous_date IS DISTINCT FROM dl.deadline_date THEN 'changed'
                 WHEN dl.deadline_date = CURRENT_DATE + 1 THEN 'urgent_24h'
                 WHEN dl.deadline_date BETWEEN CURRENT_DATE AND CURRENT_DATE + 7 THEN 'approaching'
               END AS reason
          FROM device_tokens dt
          JOIN bookmarks b ON b.user_id = dt.user_id
          JOIN conferences c ON c.id = b.conference_id
          LEFT JOIN conference_deadlines cd_abs
                 ON cd_abs.conference_id = c.id AND cd_abs.type = 'abstract'
          LEFT JOIN conference_deadlines cd_full
                 ON cd_full.conference_id = c.id AND cd_full.type = 'full_paper'
          CROSS JOIN LATERAL (
              VALUES
                ('abstract',
                 COALESCE(cd_abs.deadline, c.abstract_deadline),
                 COALESCE(cd_abs.deadline_previous, c.abstract_deadline_previous)),
                ('full_paper',
                 COALESCE(cd_full.deadline, c.full_paper_deadline),
                 COALESCE(cd_full.deadline_previous, c.full_paper_deadline_previous))
          ) AS dl(dl_type, deadline_date, previous_date)
         WHERE dl.deadline_date IS NOT NULL
    )
    SELECT candidate.fcm_token, candidate.user_id, candidate.conference_id,
           candidate.title, candidate.dl_type, candidate.deadline_date, candidate.reason
      FROM candidate
      LEFT JOIN notification_log nl
             ON nl.user_id = candidate.user_id
            AND nl.conference_id = candidate.conference_id
            AND nl.deadline_type = candidate.dl_type
            AND nl.deadline_date = candidate.deadline_date
            AND nl.reason = candidate.reason
            AND (candidate.reason <> 'approaching'
                 OR nl.notified_at::date = CURRENT_DATE)
     WHERE candidate.reason IS NOT NULL
       AND nl.id IS NULL
`

// bookmarkTargetsSQLFallback mirrors the primary query on wide columns only,
// used when the conference_deadlines child table has not been migrated yet.
const bookmarkTargetsSQLFallback = `
    WITH candidate AS (
        SELECT dt.fcm_token, dt.user_id, c.id AS conference_id, c.title,
               dl.dl_type, dl.deadline_date,
               CASE
                 WHEN dl.previous_date IS NOT NULL
                  AND dl.previous_date IS DISTINCT FROM dl.deadline_date THEN 'changed'
                 WHEN dl.deadline_date = CURRENT_DATE + 1 THEN 'urgent_24h'
                 WHEN dl.deadline_date BETWEEN CURRENT_DATE AND CURRENT_DATE + 7 THEN 'approaching'
               END AS reason
          FROM device_tokens dt
          JOIN bookmarks b ON b.user_id = dt.user_id
          JOIN conferences c ON c.id = b.conference_id
          CROSS JOIN LATERAL (
              VALUES
                ('abstract', c.abstract_deadline, c.abstract_deadline_previous),
                ('full_paper', c.full_paper_deadline, c.full_paper_deadline_previous)
          ) AS dl(dl_type, deadline_date, previous_date)
         WHERE dl.deadline_date IS NOT NULL
    )
    SELECT candidate.fcm_token, candidate.user_id, candidate.conference_id,
           candidate.title, candidate.dl_type, candidate.deadline_date, candidate.reason
      FROM candidate
      LEFT JOIN notification_log nl
             ON nl.user_id = candidate.user_id
            AND nl.conference_id = candidate.conference_id
            AND nl.deadline_type = candidate.dl_type
            AND nl.deadline_date = candidate.deadline_date
            AND nl.reason = candidate.reason
            AND (candidate.reason <> 'approaching'
                 OR nl.notified_at::date = CURRENT_DATE)
     WHERE candidate.reason IS NOT NULL
       AND nl.id IS NULL
`

// bookmarkTargets runs the target query, falling back to wide columns when the
// child table is undefined.

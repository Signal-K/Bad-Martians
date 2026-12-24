/// Mirror Bad-Martians migration 5: additive objective/version fields and a
/// union-of-earned-objectives leaderboard; existing accepted wins stay intact.
/// This is an idempotent forward-only migration for the shared backend.
migrate((app) => {
  const runs = app.findCollectionByNameOrId('hm_runs')
  if (!runs.fields.getByName('objectives')) {
    runs.fields.add(new NumberField({ name: 'objectives', onlyInt: true, min: 0, max: 7 }))
  }
  if (!runs.fields.getByName('rules_version')) {
    runs.fields.add(new NumberField({ name: 'rules_version', onlyInt: true, min: 0 }))
  }
  app.save(runs)
  const board = app.findCollectionByNameOrId('hm_leaderboard')
  board.viewQuery = `SELECT p.user AS id, p.username AS username,
       CAST(SUM(b.score) AS INTEGER) AS score,
       CAST(SUM(b.stars) AS INTEGER) AS stars,
       CAST(COUNT(*) AS INTEGER) AS missions
FROM hm_profiles p
JOIN (
    SELECT user, level, MAX(score) AS score,
           (MAX(CASE WHEN (bits & 1) != 0 THEN 1 ELSE 0 END)
          + MAX(CASE WHEN (bits & 2) != 0 THEN 1 ELSE 0 END)
          + MAX(CASE WHEN (bits & 4) != 0 THEN 1 ELSE 0 END)) AS stars
    FROM (
        SELECT user, level, score,
               CASE WHEN rules_version >= 2 THEN COALESCE(objectives, 0)
                    WHEN stars >= 3 THEN 7
                    WHEN stars >= 2 THEN 3
                    WHEN stars >= 1 THEN 1
                    ELSE 0 END AS bits
        FROM hm_runs WHERE won = 1
    ) runs
    GROUP BY user, level
) b ON b.user = p.user
GROUP BY p.user`
  app.save(board)
}, (_app) => {
  // Do not delete populated objective/version data in a rollback.
})

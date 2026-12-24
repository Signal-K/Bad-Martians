/// Shared PocketBase training progress is derived exclusively from hm_runs
/// accepted by the Go replay verifier. Duplicate trials never mint awards.
migrate((app) => {
  const board = app.findCollectionByNameOrId('hm_leaderboard')
  board.viewQuery = board.viewQuery.replace('FROM hm_runs WHERE won = 1', 'FROM hm_runs WHERE won = 1 AND level NOT BETWEEN 821 AND 826')
  app.save(board)
  app.save(new Collection({
    name: 'hm_training_progress', type: 'view',
    listRule: 'id = @request.auth.id', viewRule: 'id = @request.auth.id',
    viewQuery: `SELECT user AS id,
       CAST(COUNT(DISTINCT level) AS INTEGER) AS trials,
       CAST(CASE WHEN COUNT(DISTINCT CASE WHEN level BETWEEN 821 AND 825 THEN level END) = 5 THEN 1 ELSE 0 END AS INTEGER) AS grip_unlocked
FROM hm_runs WHERE won = 1 AND rules_version = 4 AND level BETWEEN 821 AND 826 GROUP BY user`
  }))
}, (app) => {
  try { app.delete(app.findCollectionByNameOrId('hm_training_progress')) } catch {}
  const board = app.findCollectionByNameOrId('hm_leaderboard')
  board.viewQuery = board.viewQuery.replace(' AND level NOT BETWEEN 821 AND 826', '')
  app.save(board)
})

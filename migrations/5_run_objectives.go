package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
)

// hm_runs.objectives stores the independent star-objective bits earned by a
// run, and rules_version records which rules produced them. The leaderboard
// unions objective bits across a player's winning runs so it matches the
// local campaign progress: earning Finish+Goal on one run and Finish+Par on
// another gives all three stars. Older records had coupled stars; their bits
// are derived from stars when rules_version is below 2.
func init() {
	oldBoardQuery := `
SELECT p.user AS id,
       p.username AS username,
       CAST(SUM(b.score) AS INTEGER) AS score,
       CAST(SUM(b.stars) AS INTEGER) AS stars,
       CAST(COUNT(*) AS INTEGER) AS missions
FROM hm_profiles p
JOIN (SELECT user, level, MAX(score) AS score, MAX(stars) AS stars
      FROM hm_runs WHERE won = 1 GROUP BY user, level) b ON b.user = p.user
GROUP BY p.user`
	newBoardQuery := `
SELECT p.user AS id,
       p.username AS username,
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

	m.Register(func(app core.App) error {
		runs, err := app.FindCollectionByNameOrId("hm_runs")
		if err != nil {
			return err
		}
		if runs.Fields.GetByName("objectives") == nil {
			runs.Fields.Add(&core.NumberField{Name: "objectives", OnlyInt: true, Min: types.Pointer(0.0), Max: types.Pointer(7.0)})
		}
		if runs.Fields.GetByName("rules_version") == nil {
			runs.Fields.Add(&core.NumberField{Name: "rules_version", OnlyInt: true, Min: types.Pointer(0.0)})
		}
		if err := app.Save(runs); err != nil {
			return err
		}
		board, err := app.FindCollectionByNameOrId("hm_leaderboard")
		if err != nil {
			return err
		}
		board.ViewQuery = newBoardQuery
		return app.Save(board)
	}, func(app core.App) error {
		if board, err := app.FindCollectionByNameOrId("hm_leaderboard"); err == nil {
			board.ViewQuery = oldBoardQuery
			if err := app.Save(board); err != nil {
				return err
			}
		}
		runs, err := app.FindCollectionByNameOrId("hm_runs")
		if err != nil {
			return nil
		}
		runs.Fields.RemoveByName("objectives")
		runs.Fields.RemoveByName("rules_version")
		return app.Save(runs)
	})
}

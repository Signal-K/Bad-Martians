package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	m "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
	"strings"
)

func init() {
	m.Register(func(app core.App) error {
		board, err := app.FindCollectionByNameOrId("hm_leaderboard")
		if err != nil {
			return err
		}
		board.ViewQuery = strings.Replace(board.ViewQuery, "FROM hm_runs WHERE won = 1", "FROM hm_runs WHERE won = 1 AND level NOT BETWEEN 821 AND 826", 1)
		if err = app.Save(board); err != nil {
			return err
		}
		train := core.NewViewCollection("hm_training_progress")
		train.ListRule, train.ViewRule = types.Pointer("id = @request.auth.id"), types.Pointer("id = @request.auth.id")
		train.ViewQuery = `SELECT user AS id, CAST(COUNT(DISTINCT level) AS INTEGER) AS trials, CAST(CASE WHEN COUNT(DISTINCT CASE WHEN level BETWEEN 821 AND 825 THEN level END)=5 THEN 1 ELSE 0 END AS INTEGER) AS grip_unlocked FROM hm_runs WHERE won=1 AND rules_version=4 AND level BETWEEN 821 AND 826 GROUP BY user`
		return app.Save(train)
	}, func(app core.App) error {
		if train, err := app.FindCollectionByNameOrId("hm_training_progress"); err == nil {
			if err = app.Delete(train); err != nil {
				return err
			}
		}
		board, err := app.FindCollectionByNameOrId("hm_leaderboard")
		if err != nil {
			return err
		}
		board.ViewQuery = strings.Replace(board.ViewQuery, " AND level NOT BETWEEN 821 AND 826", "", 1)
		return app.Save(board)
	})
}

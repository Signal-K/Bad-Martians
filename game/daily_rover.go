package game

import "encoding/json"

type savedDailyRover struct {
	Version int    `json:"version"`
	Date    string `json:"date"`
	Name    string `json:"name"`
	Design  Design `json:"design"`
}

func validDailyDesign(d Design) bool {
	if len(d.Cells) == 0 || len(d.Cells) > GridW*GridH {
		return false
	}
	cells := make(map[[2]int]bool, len(d.Cells))
	for _, c := range d.Cells {
		point := [2]int{c.X, c.Y}
		_, exists := PartOf(c.K)
		if c.X < 0 || c.X >= GridW || c.Y < 0 || c.Y >= GridH || cells[point] || !exists {
			return false
		}
		cells[point] = true
	}
	return true
}

func dailyRoverSnapshot(s *Session) (savedDailyRover, []byte) {
	if s.DailyDate == "" || !validDailyDesign(s.Design) {
		return savedDailyRover{}, nil
	}
	snapshot := savedDailyRover{Version: 1, Date: s.DailyDate, Name: s.Name, Design: Design{Cells: append([]Cell(nil), s.Design.Cells...)}}
	b, _ := json.Marshal(snapshot)
	return snapshot, b
}

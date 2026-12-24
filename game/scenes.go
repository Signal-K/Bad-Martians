package game

import (
	"github.com/signal-k/haphazard-martians/engine"
)

// Scene names. Every scene below registers a type, a layout and a fixture.
const (
	SceneTraining = "training"
	SceneMap      = "map"
	SceneMenu     = "menu"
	SceneBuild    = "build"
	SceneLaunch   = "launch"
	SceneRun      = "run"
	SceneResult   = "result"
	SceneTravel   = "travel"
	SceneReview   = "review"
	SceneStyle    = "style"
	// SceneAccount shows sync state, username, daily history and the leaderboard.
	SceneAccount = "account"
	// SceneScrapbook presents saved rover designs and reusable presets.
	SceneScrapbook = "scrapbook"
	// SceneDaily shows the authored daily schedule and the player's results.
	SceneDaily         = "daily"
	SceneDailyBriefing = "daily-briefing"
	SceneLevelEditor   = "level-editor"
	// SceneBriefing hands out an expedition's kit before its first mission.
	SceneBriefing = "briefing"
)

// FixtureLevel is the level the build, launch and drive fixtures open on. Hosts set it from
// ?level= (web) or -level (desktop) so any level, such as the moons (KES-490), can be opened alone.
var FixtureLevel = 1

// Setup registers every scene. Opening the menu is left to the host so any
// scene can be opened first (see OpenStandalone).
func Setup(g *engine.Game) {
	g.RegisterScene(engine.SceneMeta{
		Name: SceneMap, Title: "Mars map", Type: engine.TypeMenu, Layout: LayoutMap,
		Fixture: func(*engine.Game) any { return nil },
	}, mapScene)
	g.RegisterScene(engine.SceneMeta{Name: SceneTraining, Title: "Rover driving school", Type: engine.TypeMenu, Layout: LayoutCenter, Fixture: func(*engine.Game) any { return nil }}, trainingScene)
	g.RegisterScene(engine.SceneMeta{
		Name: SceneMenu, Title: "Mission select", Type: engine.TypeMenu, Layout: LayoutCenter,
		Fixture: func(*engine.Game) any { return nil },
	}, menuScene)
	g.RegisterScene(engine.SceneMeta{
		Name: SceneBuild, Title: "Rover bay", Type: engine.TypeBuild, Layout: LayoutBay,
		Fixture: func(g *engine.Game) any { return NewSessionFor(g.Host, GetLevel(FixtureLevel)) },
	}, buildScene)
	g.RegisterScene(engine.SceneMeta{
		Name: SceneLaunch, Title: "Name your rover", Type: engine.TypeBuild, Layout: LayoutCenter,
		Fixture: func(g *engine.Game) any {
			s := NewSessionFor(g.Host, GetLevel(FixtureLevel))
			if len(s.Design.Cells) == 0 { // bays start empty; launching needs a rover
				s.Design = StarterDesign()
			}
			return s
		},
	}, launchScene)
	g.RegisterScene(engine.SceneMeta{
		Name: SceneRun, Title: "Drive", Type: engine.TypePlay, Layout: LayoutHUD,
		Fixture: func(g *engine.Game) any {
			s := NewSessionFor(g.Host, GetLevel(FixtureLevel))
			if len(s.Design.Cells) == 0 { // bays start empty; the standalone drive needs a rover
				s.Design = StarterDesign()
			}
			return s
		},
	}, runScene)
	g.RegisterScene(engine.SceneMeta{
		Name: SceneResult, Title: "Mission debrief", Type: engine.TypeResults, Layout: LayoutCenter,
		Fixture: func(g *engine.Game) any { return sampleResult(g) },
	}, resultScene)

	g.RegisterScene(engine.SceneMeta{
		Name: SceneBriefing, Title: "Expedition briefing", Type: engine.TypeMenu, Layout: LayoutCenter,
		Fixture: func(*engine.Game) any { return NewExpedition() },
	}, briefingScene)
	g.RegisterScene(engine.SceneMeta{
		Name: SceneTravel, Title: "Travel to the next site", Type: engine.TypeTravel, Layout: LayoutTravel,
		Fixture: func(*engine.Game) any { e := NewExpedition(); e.Index = 1; e.Rover = StarterDesign(); return e },
	}, travelScene)
	g.RegisterScene(engine.SceneMeta{
		Name: SceneAccount, Title: "Account", Type: engine.TypeMenu, Layout: LayoutCenter,
		Fixture: func(*engine.Game) any { return nil },
	}, accountScene)
	g.RegisterScene(engine.SceneMeta{
		Name: SceneDaily, Title: "Daily Missions", Type: engine.TypeMenu, Layout: LayoutDaily,
		Fixture: func(*engine.Game) any { return nil },
	}, dailyScene)
	g.RegisterScene(engine.SceneMeta{
		Name: SceneScrapbook, Title: "Rover scrapbook", Type: engine.TypeMenu, Layout: LayoutCenter,
		Fixture: func(*engine.Game) any { m, _ := DailyMissionFor(Today()); return m },
	}, scrapbookScene)
	g.RegisterScene(engine.SceneMeta{
		Name: SceneDailyBriefing, Title: "Daily briefing", Type: engine.TypeMenu, Layout: LayoutCenter,
		Fixture: func(*engine.Game) any { m, _ := DailyMissionFor(Today()); return m },
	}, dailyBriefingScene)
	g.RegisterScene(engine.SceneMeta{
		Name: SceneStyle, Title: "Style sheet", Type: engine.TypeDebug, Layout: LayoutCenter,
		Fixture: func(*engine.Game) any { return nil },
	}, styleScene)
	g.RegisterScene(engine.SceneMeta{
		Name: SceneLevelEditor, Title: "Level editor", Type: engine.TypeSandbox, Layout: LayoutEditor,
		Fixture: func(*engine.Game) any { return nil },
	}, levelEditorScene)
}

func newScene() *engine.Scene {
	s := &engine.Scene{}
	s.Cam = engine.Camera{Zoom: 1, Pos: engine.V(ScreenW/2, ScreenH/2)}
	return s
}

// addBackdrop draws the nebula on layer 0.
func addBackdrop(s *engine.Scene) {
	AddDraw(s, 0, func(_ engine.Camera, r engine.Renderer) { drawBackdrop(r) })
}

// addTitle draws the scene title (and a one-line subtitle) in the title region.
func addTitle(s *engine.Scene, text, sub string) {
	AddDrawAt(s, 9, 0, -1, func(_ engine.Camera, r engine.Renderer) {
		r.Text(text, 28, 16, sizeTitle, colInk, engine.AlignLeft)
		if sub != "" {
			r.Text(sub, 28, 54, sizeBody, colMuted, engine.AlignLeft)
		}
	})
}

// addBack adds the standard bottom-left back tile.
func addBack(s *engine.Scene, onClick func()) *Button {
	b := AddButton(s, 24, 470, 60, 60, "Back", onClick)
	b.Icon, b.HideLabel = IconBack, true
	return b
}

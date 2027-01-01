package game

import "github.com/signal-k/haphazard-martians/engine"

// Layouts are the shared bones of the UI. A scene picks one and arranges its
// widgets inside the named regions.
var (
	// LayoutTravel separates the journey window from its action strip.
	LayoutTravel = engine.Layout{Name: "travel", Regions: map[string]engine.Rect{
		"title":   {X: 0, Y: 0, W: ScreenW, H: 100},
		"journey": {X: 0, Y: 100, W: ScreenW, H: 360},
		"actions": {X: 0, Y: 460, W: ScreenW, H: 80},
	}}
	// LayoutCenter: a title band over one wide content area.
	LayoutCenter = engine.Layout{Name: "center", Regions: map[string]engine.Rect{
		"title": {X: 0, Y: 0, W: ScreenW, H: 100},
		"main":  {X: 0, Y: 100, W: ScreenW, H: 440},
	}}
	// LayoutDaily gives month navigation its own touch region between the title
	// and weekday row, while keeping the calendar, detail panel, and back action
	// inside clear screen regions.
	LayoutDaily = engine.Layout{Name: "daily", Regions: map[string]engine.Rect{
		"title":    {X: 0, Y: 0, W: ScreenW, H: 80},
		"month":    {X: 416, Y: 80, W: 112, H: 48},
		"calendar": {X: 20, Y: 150, W: 590, H: 380},
		"detail":   {X: 620, Y: 98, W: 312, H: 362},
		"back":     {X: 0, Y: 460, W: 620, H: 80},
	}}
	// LayoutMap: the Option C route. Header actions, the dioramas and the
	// contextual action strip have distinct, non-overlapping regions.
	LayoutMap = engine.Layout{Name: "map", Regions: map[string]engine.Rect{
		"title": {X: 0, Y: 0, W: ScreenW, H: 80},
		"map":   {X: 0, Y: 80, W: ScreenW, H: 340},
		"panel": {X: 0, Y: 420, W: ScreenW, H: 120},
	}}
	// LayoutBay: the rover bay. A slim top bar, the build grid standing in the
	// world over the mission's real terrain, and a parts tray along the bottom.
	LayoutBay = engine.Layout{Name: "bay", Regions: map[string]engine.Rect{
		"title": {X: 0, Y: 0, W: ScreenW, H: 64},
		"bay":   {X: 0, Y: 64, W: ScreenW, H: 356},
		"tray":  {X: 0, Y: 420, W: ScreenW, H: 120},
	}}
	// LayoutEditor: a title/tool band over two equal docks and the landscape.
	LayoutEditor = engine.Layout{Name: "editor", Regions: map[string]engine.Rect{
		"top":      {X: 0, Y: 0, W: ScreenW, H: editorHeaderH},
		"left":     {X: 0, Y: editorHeaderH, W: editorDockW, H: ScreenH - editorHeaderH},
		"viewport": {X: editorViewX, Y: editorViewY, W: editorViewW, H: editorViewH},
		"right":    {X: editorViewX + editorViewW, Y: editorHeaderH, W: editorDockW, H: ScreenH - editorHeaderH},
	}}
	// LayoutHUD: the world fills the screen; a slim top bar and a control strip.
	LayoutHUD = engine.Layout{Name: "hud", Regions: map[string]engine.Rect{
		"hud":      {X: 0, Y: 0, W: ScreenW, H: 64},
		"main":     {X: 0, Y: 64, W: ScreenW, H: 476},
		"controls": {X: 0, Y: 430, W: ScreenW, H: 110},
	}}
)

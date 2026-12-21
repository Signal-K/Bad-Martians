package game

import "github.com/signal-k/haphazard-martians/engine"

// editorArg carries a draft through a playtest and back. It contains data only;
// the authoring scene and its controls are compiled only with hm_editor.
type editorArg struct {
	Def                                              LevelDef
	Cam                                              engine.Camera
	KeepState                                        bool
	ShowGrid, ShowMarkers, Snap, Multi, InspectLevel bool
	Selection                                        []editorSel
	Undo, Redo                                       []LevelDef
	HierScroll, PropScroll                           int
}

type editorSel struct {
	Kind  string
	Index int
}

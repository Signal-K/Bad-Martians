//go:build hm_editor

package game

import "github.com/signal-k/haphazard-martians/engine"

func addEditorContract(want map[string]engine.SceneType) { want[SceneLevelEditor] = engine.TypeSandbox }

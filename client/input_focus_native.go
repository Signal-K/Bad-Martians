//go:build !js || !wasm

package client

func textEntryActive() bool { return false }

//go:build js && wasm

package client

import (
	"strings"

	"syscall/js"
)

// textEntryActive keeps game shortcuts from firing while the HTML host owns
// keyboard focus, such as in the account and rover-name dialogs.
func textEntryActive() bool {
	doc := js.Global().Get("document")
	if !doc.Truthy() {
		return false
	}
	active := doc.Get("activeElement")
	if active.Truthy() {
		tag := strings.ToLower(active.Get("tagName").String())
		if tag == "input" || tag == "textarea" || tag == "select" || active.Get("isContentEditable").Bool() {
			return true
		}
	}
	return doc.Call("querySelector", "dialog[open]").Truthy()
}

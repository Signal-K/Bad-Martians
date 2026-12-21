.PHONY: all wasm editor-wasm editor server run editor-run test test-editor test-wasm desktop clean playtest
GO ?= go
GOROOT_DIR := $(shell $(GO) env GOROOT)

all: wasm server

# Browser build: WASM + the matching wasm_exec.js from the same toolchain.
wasm:
	GOOS=js GOARCH=wasm $(GO) build -ldflags="-s -w" -o web/game.wasm ./cmd/wasm
	install -m 644 "$(GOROOT_DIR)/lib/wasm/wasm_exec.js" web/wasm_exec.js

# Private maintainer build. This output is outside web/ and is not embedded by
# the production server. It uses the same browser host and local draft storage.
editor-wasm:
	GOOS=js GOARCH=wasm $(GO) build -tags hm_editor -ldflags="-s -w" -o maintainer/game-editor.wasm ./cmd/wasm
	install -m 644 "$(GOROOT_DIR)/lib/wasm/wasm_exec.js" web/wasm_exec.js

# Local-only maintainer app: http://127.0.0.1:8091/maintainer/editor.html?scene=level-editor
editor-run: editor-wasm
	python3 -m http.server 8091 --bind 127.0.0.1

editor: editor-run

server:
	$(GO) build -o bin/server ./cmd/server

# Local backend + PWA at http://127.0.0.1:8090 (admin UI at /_/).
run: wasm
	$(GO) run ./cmd/server serve --http 127.0.0.1:8090

test:
	$(GO) test ./...

# Include the optional maintainer scene and engine inspector tests.
test-editor:
	$(GO) test -tags hm_editor ./...

# The server replays drives recorded in browsers (MAR-62), so the sim must give
# the same bits under WASM. Runs the replay tests in Node with a clean
# environment (a big one overflows the WASM argument limit).
test-wasm:
	printf '#!/bin/sh\nexec env -i PATH="$$PATH" "$(GOROOT_DIR)/lib/wasm/go_js_wasm_exec" "$$@"\n' > bin-wasmexec.sh && chmod +x bin-wasmexec.sh
	GOOS=js GOARCH=wasm $(GO) test ./game -run 'Replay|CheckRun|InputRecorder' -exec $(CURDIR)/bin-wasmexec.sh; rc=$$?; rm -f bin-wasmexec.sh; exit $$rc

desktop:
	$(GO) run ./cmd/desktop

clean:
	rm -rf bin web/game.wasm web/wasm_exec.js pb_data

# Browser-rendered scene coverage; install Playwright and Chromium first.
visual-test: wasm
	node tests/visual/scenes.cjs

# Headless balance playtest of the expedition economy (KES-517, KES-518).
# Override numbers to compare: make playtest ARGS="-start 20,24,36 -par 0,2,4"
playtest:
	$(GO) run ./cmd/playtest -out docs/playtest/expedition-economy.md $(ARGS)

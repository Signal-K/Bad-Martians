.PHONY: all wasm server run test test-wasm desktop clean playtest authoring-check authoring-compile
GOROOT_DIR := $(shell go env GOROOT)

all: wasm server

# Browser build: WASM + the matching wasm_exec.js from the same toolchain.
wasm: authoring-check
	GOOS=js GOARCH=wasm go build -ldflags="-s -w" -o web/game.wasm ./cmd/wasm
	install -m 644 "$(GOROOT_DIR)/lib/wasm/wasm_exec.js" web/wasm_exec.js

server: authoring-check
	go build -o bin/server ./cmd/server

# Local backend + PWA at http://127.0.0.1:8090 (admin UI at /_/).
run: wasm
	go run ./cmd/server serve --http 127.0.0.1:8090

test: authoring-check
	go test ./...

# The server replays drives recorded in browsers (MAR-62), so the sim must give
# the same bits under WASM. Runs the replay tests in Node with a clean
# environment (a big one overflows the WASM argument limit).
test-wasm:
	printf '#!/bin/sh\nexec env -i PATH="$$PATH" "$(GOROOT_DIR)/lib/wasm/go_js_wasm_exec" "$$@"\n' > bin-wasmexec.sh && chmod +x bin-wasmexec.sh
	GOOS=js GOARCH=wasm go test ./game -run 'Replay|CheckRun|InputRecorder' -exec $(CURDIR)/bin-wasmexec.sh; rc=$$?; rm -f bin-wasmexec.sh; exit $$rc

desktop: authoring-check
	go run ./cmd/desktop

clean:
	rm -rf bin web/game.wasm web/wasm_exec.js pb_data

# Browser-rendered scene coverage; install Playwright and Chromium first.
visual-test: wasm
	node tests/visual/scenes.cjs

# Headless balance playtest of the expedition economy (KES-517, KES-518).
# Override numbers to compare: make playtest ARGS="-start 20,24,36 -par 0,2,4"
playtest:
	go run ./cmd/playtest -out docs/playtest/expedition-economy.md $(ARGS)

authoring-check:
	python3 scripts/compile-takeon-levels.py --check

authoring-compile:
	mkdir -p bin
	go build -buildvcs=false -o bin/takeonlevels ./cmd/takeonlevels
	python3 scripts/compile-takeon-levels.py --write --validator bin/takeonlevels

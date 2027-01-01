#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
GO="${GO:-go}"
out="${1:-dist-guest}"
mkdir -p "$out"
python3 scripts/compile-takeon-levels.py --check
GOOS=js GOARCH=wasm "$GO" build -buildvcs=false -ldflags='-s -w' -o "$out/game.wasm" ./cmd/wasm
cp web/{host.js,progress-sync.js,index.html,manifest.webmanifest,sw.js} "$out/"
cp -r web/icons "$out/"
cp "$("$GO" env GOROOT)/lib/wasm/wasm_exec.js" "$out/"
printf 'window.HM_CONFIG = { api: "", clerk: "", build: "reconstructed-C-v1", posthog: { key: "", host: "" } };\n' > "$out/config.js"
sed -i 's/haphazard-martians-v1/haphazard-martians-reconstructed-C-v1-boot1/' "$out/sw.js"
(cd "$out"; find . -type f ! -name SHA256SUMS -print0 | sort -z | xargs -0 sha256sum > SHA256SUMS)

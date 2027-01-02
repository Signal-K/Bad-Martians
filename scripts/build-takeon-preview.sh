#!/usr/bin/env bash
# Separate guest-only preview; never deploy or edit normal host.
set -euo pipefail
cd "$(dirname "$0")/.."
root="$PWD"; module="$(realpath "${1:?exact TakeOn checkout required}")"; out="$(realpath -m "${2:?new output directory required}")"; qa="${3:-}"
[ ! -e "$out" ] || { echo "Use a new output directory" >&2; exit 1; }
GO="${GO:-go}"
python3 scripts/compile-takeon-levels.py --check
python3 scripts/validate-takeon.py "$module" --go "$GO"
python3 scripts/generate-preview-bundle.py
mkdir -p "$out"
work="$(mktemp -d "$out/.work.XXXXXX")";trap 'rm -rf "$work"' EXIT
(cd "$work"; GOWORK=off "$GO" work init "$root" "$root/preview" "$module/go")
export GOWORK="$work/go.work"
"$GO" work edit -replace="github.com/signal-k/haphazard-martians@v0.0.0=$root" -replace="github.com/Signal-K/takeon-go@v0.0.0=$module/go"
(cd preview; "$GO" test -tags engine_minimal -buildvcs=false .; GOOS=js GOARCH=wasm "$GO" build -tags engine_minimal -trimpath -buildvcs=false -ldflags='-s -w' -o "$out/game.wasm" .)
gzip -n -9 -c "$out/game.wasm" > "$out/game.wasm.gz"
cp preview/{index.html,preview.css,preview.js} "$out/"
cp "$("$GO" env GOROOT)/lib/wasm/wasm_exec.js" "$out/"
if [ "$qa" = "--qa" ]; then
 printf 'window.TAKEON_PREVIEW_QA_ORIGIN = "http://127.0.0.1:8879";\n' > "$out/preview-config.js"
else
 printf 'window.TAKEON_PREVIEW_QA_ORIGIN = null;\n' > "$out/preview-config.js"
fi
cat > "$out/_headers" <<'HEADERS'
/*
  Content-Security-Policy: default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; connect-src 'self'; style-src 'self'; img-src 'self' data: blob:; frame-ancestors https://takeon-scene-lab.liam333445.chatgpt.site
  Referrer-Policy: no-referrer
  X-Content-Type-Options: nosniff
  Cache-Control: no-store
HEADERS
[ "$(stat -c %s "$out/game.wasm")" -lt $((25*1024*1024)) ]
(cd "$out"; find . -maxdepth 1 -type f ! -name SHA256SUMS -print0|sort -z|xargs -0 sha256sum > SHA256SUMS)
wc -c "$out/game.wasm"

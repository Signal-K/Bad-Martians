# Isolated HM TakeOn live preview (review-only)

This is a **separate static Go/WASM build**, not a production HM build or a
second editor. The previous review/takeon-level-editor-pilot remains untouched.
It reuses the actual HM game renderer, drive controls and existing editor
playtest semantics on a legal authored rover design. The Host never reads or
writes localStorage, account progress, telemetry, photos, runs or network.
A completion is shown in the game only. It earns no campaign credit.

Build with the pinned TakeOn checkout and Go 1.27:

```sh
GO=/path/to/go bash scripts/build-takeon-preview.sh /path/to/pinned/takeon /path/to/new-output
```

The script checks native generated-data drift, validates the exact pinned
TakeOn module digest, generates the inert baseline bundle from the approved
repo content, tests all 23 levels, then builds a separate WASM executable
with an explicit local Go workspace. `preview/bundle.json` is generated at build;
the source authority is still content/levels, content/scenes, registry and
world. The normal game build and approved review branch are not deployed.

## Hosting contract

Host only these six files together under the owner-private editor's
`/preview/hm/` path; all URLs are relative:

- index.html
- preview.css
- preview.js
- preview-config.js (private config has QA origin null)
- wasm_exec.js (exact Go toolchain shim)
- game.wasm.gz (raw WASM is proof only; gzip is streamed in browser)

Serve gzip bytes as application/octet-stream, no Content-Encoding; loader
also handles a server that explicitly marks gzip encoding and browser already
decompresses it. Modern DecompressionStream is required. The only fetch
is same-origin gzip GET using the owner's private Site session cookies.
No ordinary HM host.js, API, Clerk, PostHog, service worker or save sync.
Apply the supplied CSP **only to the preview path**, not to the editor.
Use frame-ancestors https://takeon-scene-lab.liam333445.chatgpt.site,
no wildcard. JS also checks exact event.origin AND event.source === parent.
`--qa` adds only the explicit local origin http://127.0.0.1:8879; never deploy
QA config.

## Parent message protocol

Use exact same-origin target origin, never "*".
`{type:"takeon-preview-hello"}` requests a ready status.
`{type:"takeon-preview-request",levelId:"hm-01",revision:"<64 lowercase hex>",content:<complete TakeOn Level object>}`
must hash the UTF-8 bytes of JSON.stringify(content) with SHA-256 (no prefix).
The runtime checks content size, unique JSON keys/trailing data, exact revision,
selected existing hm-01..hm-23 identity, fixed scene binding, generic pinned
TakeOn Candidate schema, ordered allowlisted actions, immutable legacy
metadata and actual HM ParseLevel/ValidateLevel. Unknown operations, changed
gravity/site binding or invalid geometry cannot start a preview.

`{type:"takeon-preview-reset",levelId,revision}` resets only a matching validated
draft. In-game Retry/Abort also reset external isolated sessions.

Child messages:
- takeon-preview-ready: game:"hm", revision/levelId (empty if no selected level).
- takeon-preview-result: game:"hm", revision, levelId, status:"started",
  actual levelHash, terrainHash, length, samples, memoryOnly:true. Emitted
  after the real scene draws; **not a completion or award receipt**.
- takeon-preview-error: revision, levelId, message. The existing validated
  preview remains unchanged on failure.

The complete result UI is the actual game result, not an automated solver.

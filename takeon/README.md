# HM game-owned TakeOn level editor pilot

Review only, based on the recovered Jan 1 approved Map C guest-review source
(the separate baseline commit preserves recovery provenance). This pilot retains
all 23 campaign levels, numeric progress IDs, chapter boundaries, old daily
missions, gameplay/physics, artwork and UI. No production deployment or account
migration. No origin data or limits changes: historical kit/credits/rule metadata
remain frozen for compatibility; the current unlimited parts runtime is unchanged.

- `project.takeon.json` pins the same TakeOn module revision and integrity as
  the Landnám pilot. `world/system.json` uses stable shared solar body IDs and
  six conceptual, non-measured HM location anchors. `content/scenes/` defines six
  course templates, style and camera references. The HM renderer remains native
  Go; these declarations do not replace the runtime art/physics.
- `content/levels/hm-01.ssjson`…`hm-23.ssjson` are the authoritative editable SSJSON TakeOn Level/Action
  files. Course configuration (length, seed, hill, traction, par), materials,
  gaps, features, ramps and sample markers become the existing HM LevelDef.
  Fixed action order and allowlist prevent arbitrary execution. Finish is the
  existing goal gate, not a command granting completion.
- `takeon/level-identity.json` freezes legacy ID/name/blurb/theme/rules metadata.
  `takeon/registry.json` is the game-owned action vocabulary; both are pinned
  read-only during this pilot, including gravity/body identity and old kit
  metadata. `baseline-hashes.txt` records actual original gameplay/terrain hashes.
- `game/data/levels/NN.json` are generated, checked-in v1 native artifacts.
  Existing `game.LoadLevels`, `ParseLevel`, `ValidateLevel` and `BuildLevel`
  are the authority. No runtime file loader or save namespace was replaced.
  All normal builds check drift. Explicit compile validates all generated levels
  with actual HM parser and geometry, then rewrites only changed output files.

## Commands (local review only)

```bash
python3 scripts/validate-takeon.py /path/to/pinned/takeon --go /path/to/go
python3 scripts/compile-takeon-levels.py --check
python3 scripts/test-takeon-levels.py
make authoring-compile
make authoring-check
GOFLAGS=-trimpath GO=/path/to/go bash scripts/build-guest-reconstruction.sh /tmp/hm-guest-preview
```

The original daily mission/rotation JSON stays untouched. A level geometry edit
may change the terrain golden intentionally; do not update production golden
values or server verifier until that content revision has separate approval and
compatibility proof. Compiled guest review is backend/Clerk/analytics disabled.

## Proposed editor embed (not implemented)

Use an isolated, pinned guest-build iframe with an exact-origin message channel.
The editor bridge invokes the same pinned module validator and HM compiler,
passes only its validated native level document (bounded bytes, no scripts) to
a review-only WASM command, and verifies its revision/digest. Add an exported
Go game wrapper for the existing `ParseLevel` → `BuildLevel` →
`PlaytestDesign` flow and the existing `Session.Editor` playtest path
(`game/scene_level_editor.go`); dispatch it via a queued main-thread request in
`client.App.Update`, not direct JS thread mutation. The actual game result code
already skips progress recording and run emission for `Session.Editor`.
Additionally use a dedicated in-memory engine.Host for all save/emit/photo
operations, no original guest/account localStorage, no network or analytics,
and no production service worker. Return explicit started/validated/error
messages with source digest, never auto-submit a run or write to the campaign.
Only a verified guest build, not synthetic Canvas art, should represent game
playability; existing editor wireframe is not that runtime bridge.

## SSJSON 0.1 (KES-589)

The 23 authored campaign level files now use the exact shared TakeOn
`@takeon/ssjson` 0.1.0 parser pinned to revision
361e9d49604f6628f6ababa120c6cbd11c4e807b (SHA256 recorded and checked in
`scripts/vendor/ssjson/PIN.json`). Node 24 was used for the shared source
parser; Python continues to own the existing game-specific compile and
domain validation. The original 23 `.json` authoring files are generated
compatibility mirrors for the older pinned native Go editor, not independent
editable source. A JSON-only checkout remains compatible.

```sh
python3 scripts/compile-takeon-levels.py --check
python3 scripts/test-takeon-levels.py
# For an intentional SSJSON level edit, the existing native validator is
# still mandatory. Build it with the repository's required Go 1.27:
go build -buildvcs=false -o bin/takeonlevels ./cmd/takeonlevels
python3 scripts/compile-takeon-levels.py --write --validator bin/takeonlevels
```

The compiler independently validates the SSJSON payload via the existing
actual domain compiler and proves the legacy mirror compiles to equal data.
Equivalent legacy numeric serialization is retained to preserve the exact
previous Python output bytes (including 1 vs 1.0). Drift fails `--check`;
mirror updates are only written after the existing native validator has
accepted proposed generated runtime documents. Exact previous serialized
compiler hashes are retained in `ssjson-compiled-sha256.json`. All 23 match,
and embedded `game/data/levels/*.json` remain byte-identical. No Go runtime
or game mechanics changed. Physical-device/native rebuild is unverified in
this session. Daily mission runtime files remain unchanged; their published
SSJSON template is unbound until a dedicated authoring adapter exists.

### Daily mission source catalog (read-only)

`content/daily-missions/` contains all 45 existing dated mission records and
`content/daily-rotation/` all five authored rotation templates as SSJSON
snapshots, copied exactly from the Scene Lab catalog. They retain the complete
legacy source data, including rewards and part metadata, without claiming the
runtime enforces every legacy field. The dated entries do not invent UTC
availability; HM's existing runtime chooses local calendar dates. Rotation
templates are not independently scheduled missions.

Run `node scripts/check-daily-ssjson.mjs` to check the shared parser pin,
complete one-to-one inventory, source and snapshot bytes, identity, and exact
semantic equivalence. `takeon/daily-snapshot-catalog.json` records provenance.
An intentional subsequent edit to daily JSON needs a newly reviewed snapshot
and catalog; these snapshots are NOT an editable compiler input yet. The
embedded `game/data/missions/` and `game/data/daily_rotation/` sources and
existing runtime/build scheduling remain unchanged.

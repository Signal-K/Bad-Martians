# Architecture

## Goals

- A Unity/Godot-shaped runtime from day one: **GameObjects**, **Components**,
  **Scenes**, and a **physics world**, so later games and tools share it.
- One graphics codebase for web (PWA), then iOS/Android.
- Game rules independent of any renderer, platform or backend.

## Runtime (`engine/`)

- `GameObject` has a transform, tag, draw layer and components. A component is
  any value; it opts into behaviour by implementing `Starter`, `Updater` or
  `Drawer`. `engine.Get[T](obj)` looks components up by type.
- `Scene` owns objects and a camera, runs `Start`/`Update` on a **fixed 60 Hz
  step** and draws in layer order. `OnUpdate` holds scene-level logic.
- `Game` accumulates frame time into fixed steps, latches press/release edges so
  a tap is never lost on a frame with no step, and switches scenes at frame
  boundaries (`Load(name, arg)` is safe inside an update).
- `Renderer` (lines, circles, rects, polygons, text) and `Host` (load, save,
  emit) are the only two doors out. Everything else is pure Go.

Scenes here are also the UI: buttons are components, so menus use the same
machinery as gameplay.

## Physics (`physics/`)

Position-based dynamics, chosen because it is tiny, stable and deterministic:

- `Body` is a round particle (some are wheels with angle, spin and a motor).
- `Constraint` keeps two bodies a fixed distance apart. A rover is a lattice of
  bodies joined by constraints, so any grid layout the player draws is a valid
  vehicle with no per-design physics code.
- `Terrain` is a uniformly sampled heightfield with a material per segment.
  Friction is Coulomb in displacement space; wheels exchange slip between
  body and spin, which gives traction limits (sand slips) with no force solver.
- Mars gravity (3.71 m/s²). 10 substeps × 6 constraint iterations per step.

Rigid-body boxes and hinges can be added later behind the same `World`. See
`docs/PHYSICS.md` for the comparison against Box2D and Chipmunk and why we keep
this solver.

## Scene contract (`engine/scenemeta.go`)

Every scene registers with `Game.RegisterScene(SceneMeta, factory)`. It panics
unless the scene has:

- a **type**: menu, build, play, activity, results, sandbox or debug;
- a **layout**: named screen regions (`game/layouts.go`: `center`, `bay`,
  `hud`). Scenes with the same layout share the same bones;
- a **fixture**: the argument it needs to boot on its own.

Any scene runs alone: `?scene=build` in the browser, `go run ./cmd/desktop
-scene build`, or `Game.OpenStandalone(name)` in tests. `engine/harness.go`
has a headless `Recorder` renderer that hashes every draw call.
`game/contract_test.go` walks the registry and, for every scene, checks that it
boots alone, runs 600 frames, draws deterministically, and that every button
is on screen, inside a layout region, and at least 40 px to tap. A new scene is
covered the moment it registers.

## Design system (`game/theme.go`, `widgets.go`, `icons.go`)

The look follows Out There: black icon tiles with white glyphs, thick white
chamfered panels with neon tab labels, resource chips, segmented meters, a dark
nebula backdrop. Tokens (colours, line weight, type sizes) live in `theme.go`;
widgets (`drawPanel`, `drawTile`, `drawChip`, `drawMeter`, `Button`) in
`widgets.go` and `ui.go`; icons are drawn from primitives in `icons.go`, so
there are no image assets to keep consistent. The `style` scene shows all of it.
The assets are our own, in that style; nothing is copied from the game.

World art lives in `art.go`, also drawn from primitives: the layered sky
(sun, Phobos, parallax mesas and dunes in dust haze), the ground (strata in the
class colour, a lit crust, and pebbles, ripples, cracks or boulders seeded by
segment index so they hold still), rover parts (hex frame nodes, truss beams,
knobbly wheels whose treads turn, a hub-motor wheel, the stereo Navcam mast),
and contact shadows. The drive and the rover bay share every one of these.

## Game (`game/`)

- **Terrain classes** follow AI4Mars (soil, bedrock, sand, big rock); each maps
  to a physics material. Levels are generated deterministically from a seed
  (with multiplication-only maths, so they are bit-identical on every platform).
- **Flow**: menu, then build, run and result. Terrain review is paused while a
  real source-data flow and its design are developed. The placeholder review
  scene is not registered or offered after a mission. Previously saved labels
  and earned standalone-mission credits are retained.
- **Build scene** (the rover bay) is a 12×5 grid that stands in the world: the
  Mars sky and the mission's real start terrain sit behind and under it, and
  parts and beams use the same art as the drive (one cell = 1 m). A parts tray
  along the bottom shows each part, its cost and how many more fit the budget;
  tap, swipe sideways or drag a part onto the grid. Beams snap in as parts are
  placed, and hovering a cell previews its links. **Test drop** spawns the
  design on the start terrain with live physics and reports its tilt and
  whether the frame bends (`PoseOf`, a best-fit rotation from blueprint to
  bodies). Validation (one mast, a motor, connected, within budget) gates GO.
  The terrain map can still display a player's previously saved labels.
- **Run** (`game/run.go`) holds win/lose rules headless so tests exercise them.
  Tests assert every level is beatable by a reference rover and that the
  starter rover is not enough for level 4.
- **Launch** (`game/scene_launch.go`): GO opens a naming step before the
  drive. A generated name is suggested (`SuggestName`); the player types over
  it, shuffles, or taps it on a phone, which emits a `prompt` event that the
  web host answers with a text box (`haphazard.text`). The name rides on the
  drive HUD, photos, the debrief and the `run` event (`rover`), and carries
  to the next mission while the rover survives. A lost rover's successor gets
  a numeral ("Plucky Mule II").
- **Salvage** (`game/salvage.go`): a drive is damaged when a frame or the mast
  touches the ground (`Run.Scrapes`; the HUD shows it live). An undamaged
  finish gives back one extra part, the rover's priciest other than the mast:
  in a single mission its credits add to the next mission's budget
  (`Session.Spare`). Inside an expedition salvage pays nothing since KES-518
  (`ExpeditionSalvage = false`); the kept rover and the par reward are the
  rewards, from a 24-credit start (KES-517, see `docs/playtest/`).
- **Score** (`game/score.go`): finish 500, +150 per sample, plus up to 500 for
  speed (full at 0.6 x par, none at 2 x par, linear between). Stars are
  unchanged (finish, all samples, under par). Best score is saved per level and
  sent with the run.

## Hosts

`client/` adapts Ebitengine to `Renderer` and `Input`.

- **Web/PWA** (`cmd/wasm` + `web/`): `web/host.js` implements `Host` with
  `localStorage` and PocketBase. Run and label events queue offline and flush
  once signed in. Private per-device saves merge campaign achievements and sync
  checkpoints, tutorial, and school progress; offline saves retry on reconnect.
  A service worker caches the shell.
- **Native shells**: Ebitengine supports `ebitenmobile`, which wraps the same
  Go code in an iOS framework / Android AAR, so a Swift or Kotlin app only
  needs to host the view and implement `Host`. Nothing in `engine/`, `physics/`
  or `game/` changes.

## Backend (`cmd/server`, `migrations/`)

PocketBase with Go migrations. Auth is the built-in `users` collection; Clerk
replaces it in staging/prod by swapping the token check in front of the
collection rules.

| Collection | Access |
|---|---|
| `hm_saves` | Read and update own per-device saves; unique per (user, device) |
| `hm_runs` | Public read (leaderboard); create only as yourself; carries score |
| `hm_labels` | Read own; create as yourself; unique per (user, level, segment) |

`correct`/`gold` on labels are client-computed for now; consensus and gold
scoring should move server-side before the data is trusted.

## Not done yet

- Real AI4Mars images and server-side consensus.
- Leaderboard UI, sound, particle effects.
- Clerk, Star Sailors integration.
- Multi-touch (gas and steer at once); a single pointer is supported today.
- Native iOS/Android shells.

## Levels and missions as data

Levels are JSON files in `game/data/levels/`, daily missions in
`game/data/missions/`, and the reusable rotation in `game/data/daily_rotation/`.
All use one versioned level document (`game/leveldoc.go`) with
`schema_version`, `physics_version`, `id`, `name`, `blurb`, `theme`, `rules`,
`world` and `markers` sections. `ParseLevel` and `MarshalLevel` are the single
parser and canonical writer; unknown fields are errors, startup validation runs
inside `go test`, and the editor, import/export and development tool share the
same code. `ValidateLevel` is the shared validator: it catches impossible ramps,
overlapping or out-of-bounds gaps, out-of-bounds features and samples, missing
objective markers, invalid mixes and unusable parts kits. `LevelHash` hashes the
gameplay fields (not id, name or blurb) so a cosmetic rename keeps runs valid.

The `world.generator` holds the seed, hill, traction and AI4Mars class mix.
`Obstacle()` and `Difficulty()` give the visible obstacle load and a weighted
difficulty from those fields. Campaign ids run 1..n without gaps. Optional lander
rules live in `rules`: `parts_kit` is the offered part counts, and
`max_width`, `max_parts`, `max_motors` and `stunts_required` cap the rover.
Crevasses are authored spans in `world.gaps` (each with `at` and `width`);
ramps, terrain features and sample markers are authored lists in `world` and
`markers`. The build screen shows the rules and the tray stops at the caps.
`TestNoSingleDesignClearsEveryLevel` drives a library of rovers over every
level and fails if any one of them wins more than half the campaign.

A mission wraps a level (id 100 or more) with a `date`, `title`, `story` and a
`reward` (`credits`, `free_retry`). `MissionFor("YYYY-MM-DD")` returns the day's
mission. A test requires the reference rover to beat every shipped mission, so a
hand-authored mission that is impossible fails before it ships.

To write an edited level back into the repository, export its JSON from the
level editor and run:

```text
go run ./cmd/leveltool -in exported-level.json
go run ./cmd/leveltool -in exported-level.json -update-golden
```

`leveltool` validates the document with the shared parser, writes canonical JSON
to `game/data/levels/NN.json`, optionally refreshes the terrain golden hashes in
`game/run_test.go`, and runs the balance and golden tests.

## The level editor

The level editor (`game/scene_level_editor.go`, `SceneLevelEditor`) is a
dedicated sandbox scene on `LayoutEditor` with a clean world viewport, a palette
and scrollable hierarchy on the left, and a scrollable property inspector on the
right. It edits the same versioned level document and supports:

- palette adds for ramps, gaps, dunes, craters, banks, quicksand and samples;
- click selection, multi-select, drag with 1 m snap, pan, zoom and grid/marker
  layers;
- copy/paste/delete, undo/redo, typed and cyclic inspector fields;
- save/open visible drafts (autosave after valid edits), export and import the
  canonical level JSON;
- a validation panel that calls `ValidateLevel`;
- Playtest with a legal rover built from the level's kit, and an instant reset
  that returns to the editor. Playtest runs do not save progress or emit a
  leaderboard run.

Level tool buttons follow the same layout regions and minimum touch size as the
rest of the game.

## The in-game editor

Every scene runs inside an editor that is part of the engine (`engine/editor.go`).
Open it with F1 or the backtick key, `?edit=1` in the URL, or `haphazard.edit()`
in the browser console. It opens paused and the scene stops seeing the pointer,
so taps select instead of pressing buttons.

- Toolbar: Play/Pause (P), Step one fixed step (.), Hide, Delete (Del), Close.
- Hierarchy lists every GameObject back to front; tap a row to select it.
- Tap an object in the viewport to select it, drag to move it.
- Inspector shows name, tag, position, rotation, layer, active and components.
- A component opts in to viewport picking with `engine.Bounder` and to dragging
  with `engine.Mover`. Buttons and the rover do; objects with only a world
  position are picked at that point.

Edits are live only: they are not saved to the level or scene data.

## Screen layout and aspect ratio

Scenes are laid out in a 960×540 *design area* (`ScreenW`, `ScreenH`) that is
always shown whole and centred. The display is never letterboxed: whatever the
window's aspect ratio, the renderer draws on the whole framebuffer and the
extra area is **overscan** (`engine.Overscan`, in design units per side: extra
height above and below on a squarer screen such as an iPad, extra width at the
sides on a wide phone). The client sets it whenever the window changes shape.

- Backgrounds (sky, ground, nebula, the route map) paint to the display edge
  with `viewL/R/T/B()` and `fillView`, never to `0..ScreenW`.
- Chrome pins to an edge. `GameObject.AX/AY` (and `Button.Pin`,
  `AddDrawAt`) take -1 (left/top), +1 (right/bottom) or 0 (stay centred). The
  object is still authored in design coordinates; the engine shifts its drawing
  and the pointer/touches it sees by the overscan. A button at or below
  `actionStripY` sits on the bottom edge automatically.
- The middle of a scene (the bay grid, the world) stays centred and receives the
  spare space. Logic that reads the raw pointer (`g.In.Pointer`) must convert
  it into the space of whatever it tests (see the tray and sidebar in
  `scene_build.go`).

## Chapters and the Mars map

The 23 missions are grouped into chapters (`game/chapters.go`): Gale Crater (1–10),
Polar Ice Caps (11–15), Mount Sharp (16–20), Phobos (21), Deimos (22) and the Moon (23). Missions keep
their numbers and still unlock in order, so a chapter is a contiguous ID range; a test
checks the ranges tile the campaign and that moon chapters hold only moon missions.
To add missions, extend a chapter's `Last` or append a chapter, then give it a `Pin`.

Two scenes sit on top:

- `map` (`scene_map.go`) is the home scene: Mars, with a pin per chapter, the rover's
  journey drawn between them (driven in neon, dashed beyond), a progress ring per pin and
  the distance travelled. Tapping a pin selects it; tapping it again, or Enter chapter,
  opens it. Locked chapters can be read about but not entered. The expedition, daily
  mission, shape school and style sheet buttons live here.
- `menu` (`scene_select.go`) is one chapter's route of stops. It takes a `*Chapter`
  as its argument; with none it opens on the chapter of the last mission picked, else the
  furthest reached. Moon chapters get the airless sky. Its back button returns to the map.

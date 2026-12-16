# Haphazard Martians: game review

**Date:** 15 December 2026
**Reviewed commit:** `541ddbf` ("Build editable gameplay scene editor")
**Comparison commit:** `8cff741` (its parent), used to check whether failures were new

This review covers the campaign, parts, stars, difficulty, level editor, terrain and level system, future ludicrous parts, and code health. I read the game code and data, ran the Go tests, and ran a headless balance probe. I did not play the game in a browser or on a phone, and I did not review art, sound, frame rate, or live usability.

## 1. Summary

The core is worth keeping. The deterministic physics solver is small and well tested. Level data is validated at startup. Terrain hashes pin every campaign level. The server can replay a recorded run. These are strong foundations for a builder game.

The current build is not healthy. The latest commit changed the terrain generator for every level. It did not update the terrain hashes, the reference rovers, or the recorded replays. As a result, **20 tests fail**, the starter rover cannot finish Mission 1, and **11 of 23 campaign levels have no winning rover in the project's own reference set**. The trouble with parts, stars, and levels is real, but this regression must be fixed first.

The main problems after that are:

| Area | Verdict | Main finding |
| --- | --- | --- |
| Campaign health | **Broken now** | Latest terrain swap invalidated all 23 terrain hashes and the balance built on them. |
| Difficulty | **Unbalanced** | Before the regression, generated rovers won 100% of Mission 3 and 1.7% of Mission 20. There is no target win-rate band or human data. |
| Parts and availability | **Unclear by design** | Only five parts exist. Every mission except Mission 1 offers all of them. Availability is implied by credits and a few total caps, not by an explicit mission kit. |
| Stars | **Exploitable** | The sample star is a height check: any body picks up samples, and the middle sample hangs 3.2 m above the ground. A tall mast can collect it without driving skill. |
| Level editor | **Prototype only** | It edits a few fields of a generated level. Saved drafts cannot be reopened, cannot be parsed as level files, and are not playable as checked runs. |
| Terrain and level model | **Fragile** | A level is a seed and generator settings, not an authored course. Small generator changes move every hill, jump, sample, and gap. |
| Future parts | **Not supported yet** | The physics has no lift, per-part air drag, trigger, explosion, or breakable joint. Balloons, parachutes, and bombs need new mechanics, not only new data. |
| Code health | **Moderate clutter, not a rewrite case** | About 16,700 lines of Go. The main cost is very large scene functions and several half-retired or duplicated systems, not raw size. |

## 2. The campaign is broken right now

Running `go test ./...` on `541ddbf` gives **20 failing tests**: 19 in `game` and 1 in `runcheck`. `engine` and `physics` pass.

The latest commit replaced the three-sine hill generator in `game/level.go` with a single centre row sampled from TakeOn's voxel terrain. All 23 campaign terrain hashes changed. No level was retuned and no golden hash was updated. Two editor changes in the same commit also break the scene contract tests.

| Check | Current commit `541ddbf` | Parent commit `8cff741` |
| --- | --- | --- |
| `TestStarterFinishesLevel1` | **Fails**: starter is stuck at 24 m after 90 s | Passes: wins in 24.5 s with 2 samples |
| `TestEveryLevelBeatable` | **Fails**: no affordable reference rover wins 11 levels | Passes |
| `TestNoSingleDesignClearsEveryLevel` | **Fails**: the same 11 levels have no winner; best rover clears 6/23 | Passes: best rover clears 11/23 |
| `TestLevelTerrainGolden` | **Fails**: all 23 hashes differ | Passes |
| `TestCrevasseNeedsALongRover` | **Fails**: the long reference rover falls into the gap | Passes |
| `runcheck` `TestRunsAreChecked` | **Fails**: an honest recorded win is rejected | Not run on parent |

The 11 campaign levels with no affordable winner are 3, 6, 10, 11, 12, 14, 15, 16, 19, 20, and 22. Other failures caused by the same change include:

- 25 of the 32 authored daily missions now fail the "under par with a reference rover" test.
- Three of the five reusable daily missions fail their passability test.
- `TestReplayGolden` fails on levels 1 and 21.
- Tutorial, analytics, salvage, full-flow, and tutorial-drive tests fail because the starter cannot finish Mission 1.
- The server rejects a real Mission 1 win because the recorded inputs no longer win on the new terrain.

Two failures come from the new editor, not terrain:

- The "Level editor" button on the map is 108×38 px, below the project's 40 px touch minimum.
- The scene contract test does not accept the new editor scene type (`sandbox`).

The workflows in `.github/workflows/` run `go test ./...`, `go test ./game`, and `go test ./engine ./physics ./game ./runcheck`. This commit cannot pass any of those checks. The daily mission workflow will also fail until the campaign tests are green.

**Action:** Restore a playable campaign before any other feature work. Either revert the terrain part of `541ddbf` to the parent generator, or treat the TakeOn terrain as a deliberate re-authoring project: regenerate, retune every level and mission, update par values, hashes, replay fixtures, and reference rovers together. Do not update golden hashes alone; that would hide unwinnable levels.

## 3. Difficulty is uneven and not yet measured well

### What the baseline data shows

To measure difficulty without the current regression, I ran the project's own balance helpers on parent commit `8cff741`:

- 60 seeded legal rover designs from `GenerateDesigns(60, 7)`.
- Two scripted pilots from the game: full throttle and steady throttle with lean correction.
- Base credits and all lander rules applied.
- Every campaign level, 1 to 23.

These are bots, not people. They show the shape of the problem, not exact human win rates.

| Level | Rule | Legal generated rovers | Rovers that win | Rovers under par | Cheapest win / base budget |
| --- | --- | ---: | ---: | ---: | ---: |
| 2 Rolling Plains | none | 60 | 81.7% | 46.7% | 8 / 30 |
| 3 Small Lander | max 4 parts | 20 | **100%** | **85.0%** | 8 / 24 |
| 4 Boulder Field | none | 60 | 61.7% | 20.0% | 8 / 34 |
| 9 Twin Crevasses | 2 gaps | 60 | 8.3% | 3.3% | 14 / 44 |
| 12 Black Ice | max 6 parts | 34 | 73.5% | 38.2% | 8 / 32 |
| 13 Ice Shelf | 2 gaps | 60 | 8.3% | 3.3% | 19 / 44 |
| 18 Crevasse Ridge | 2 gaps | 60 | 8.3% | 5.0% | 14 / 44 |
| 19 Last Light | bay 4 wide | 36 | **2.8%** | 2.8% | 19 / 40 |
| 20 The Summit | gap | 60 | **1.7%** | 1.7% | 25 / 48 |
| 22 Deimos Drift | none | 60 | 10.0% | 8.3% | 12 / 46 |

The spread is large: 100% versus 1.7% win rate for the same kind of generated rover pool. Against the 35–65% target band suggested below, levels 1 (70.0%), 2 (81.7%), 3 (100%), and 12 (73.5%) are above the ceiling. Levels 19 (2.8%), 20 (1.7%), 9, 13, and 18 (each 8.3%), and 22 (10.0%) are far below the floor. Gap levels are heavily represented at the hard end, but levels 19 and 22 are hard without a gap.

Budgets are not the main constraint. On many levels the cheapest winning rover costs 8–14 credits against a base budget of 30–48 credits. That is why the tray often has enough credits to fill the bay with the best part rather than make a real choice.

### Why the current tests do not catch this

- `TestNoSingleDesignClearsEveryLevel` only checks that no single reference rover wins more than half of all 23 levels. On the parent commit, **24 of the 26** reference rovers win level 2, yet the test still passes. A level can be trivial for most rovers and the test will not notice.
- The same test only checks that at least one reference rover wins each level. A level that only one of 26 hand-made rovers can beat passes.
- The headless playtest lab (`game/playtest.go`) is used only for the three expedition stages (levels 1–3). It is not run over the campaign.
- There is no campaign target band, no difficulty curve check, and no human completion data in the repository yet.

### Daily content is about to stop

There are 32 authored daily missions, dated 2026-11-08 and 2026-11-21 through 2026-12-21. From 2026-12-22 onward there are no missions unless new files are added. The daily delivery workflow fails when fewer than three consecutive days remain, so it will fail on 20 December. The reusable rotation covers only dates before 11 December and has no rewards configured.

### What to aim for

1. Give each standard level a target band and measure it with a wider rover pool. A starting point: 35–65% of legal generated rovers win; 10–35% finish under par; the cheapest winner costs about 55–80% of the base budget. Treat these as triage limits, then confirm with human plays.
2. Run a generated balance report for all campaign levels, daily missions, and rotation missions on every level change. `cmd/playtest` already has most of the machinery.
3. Make one level idea per level and order them: introduce a part or surface, let the player practise it, then combine it with an earlier idea. The current names and blurbs already point at good lessons ("one motor wheel", "four parts", "three columns wide"); the parts tray should reflect those lessons rather than offering everything.
4. Use the editor to build chapters after the foundation is fixed. One level each for Phobos, Deimos, and the Moon is a start, not a campaign chapter.

### A concrete campaign shape

A first full release should aim for about **44 levels**, not 23. Build it from five regions of 8–10 levels:

| Region | Levels | Main ground | Example new idea |
| --- | ---: | --- | --- |
| Gale Crater and nearby plains | 10 | Soil, bedrock, early sand | Rover basics, crevasses, motor power; Grip motor unlock |
| Polar cap | 8 | Ice, frosted dunes | Low-grip surfaces, narrow bays, heavy grip builds; Balloon unlock |
| Phobos | 8 | Cratered, very low gravity | Long hops, air control, soft landings; Parachute unlock |
| Deimos | 8 | Pale dust, very low grip | Anchors, tethers, light vehicles; Bomb unlock |
| The Moon | 10 | Regolith, craters, rilles | Jump arcs, crate demolition, and a finale that combines earlier ideas |

This is an example route, not a fixed content list. Each region should follow the same learning pattern: 2 levels introduce a new idea, 3–4 let the player practise it, 2 combine it with an older idea, 1 special mission unlocks the region's headline part, and 1 finale tests the mix. Lend the new part through that special mission's kit before the player owns it, so the unlock feels earned instead of random.

After the first release, each new body or surface adds another 8–10 level region and one vehicle family. Good later candidates are Mercury for heat and steep terrain, Venus for dense air that changes balloons and parachutes, and Titan for low gravity with thick air. Add a body only when it brings a new driving rule, not only a new sky colour.

Daily and special missions support that route:

- Keep a pool of at least 20 validated reusable maps in rotation, grouped by surface and vehicle type, plus authored event missions for parts and story beats.
- Unlock headline parts through special missions. Daily missions can grant credits, cosmetics, and blueprints toward the same unlocks, so a player who misses one day is not locked out.
- Add a new mechanic to a region before asking the daily pool to use it. The daily rotation currently uses features and ramps that no campaign level teaches.

## 4. How levels choose parts and quantities

### What the game does today

A level's base parts budget is its `credits` field. The build budget is:

`base credits + daily-mission credits + saved review bonus + salvaged part value`

Expedition missions use the shared expedition credits instead.

The parts tray always offers every part in `game/parts.go`, with one exception: `bayToolsFor` hides the Grip motor on level 1 only. The number badge on each tile is `CanAdd`: remaining credits divided by the part cost, reduced by the level's limits:

- `max_parts`: total number of parts in the design.
- `max_motors`: total number of powered wheels, counting both Motor wheel and Grip motor.
- `max_width`: usable columns of the 12×5 bay.

There is no allowed-parts list, no per-part inventory, no locked-part catalog, and no part reward. The parts guide always lists all five parts, even on Mission 1 where the Grip motor is hidden from the tray.

Campaign data use:

- `max_parts`: levels 3 (4 parts), 12 (6), and 17 (5).
- `max_motors`: levels 7 (1), 10 (3), 14 (2), and 15 (2).
- `max_width`: levels 6 (3 columns), 11 (4), 16 (4), and 19 (4).
- `gaps`: levels 5, 9, 13, 18, 20, 21, and 23.
- Five levels (1, 2, 4, 8, 22) have none of these lander rules or gaps.
- No campaign level uses `stunts_required`, a ramp, or a terrain feature.

Here is the full campaign offer. Part letters: **F** Frame, **W** Free wheel, **M** Motor wheel, **A** Navcam mast, **G** Grip motor. Limits apply in addition to credits; "none" means no cap at all.

| # | Mission | Credits | Parts offered | Limits | Gaps | Body |
| ---: | --- | ---: | --- | --- | --- | --- |
| 1 | Gale Warm-up | 28 | F W M A | none | none | Mars |
| 2 | Rolling Plains | 30 | F W M A G | none | none | Mars |
| 3 | Small Lander | 24 | F W M A G | 4 parts | none | Mars |
| 4 | Boulder Field | 34 | F W M A G | none | none | Mars |
| 5 | First Crevasse | 40 | F W M A G | none | 1 × 3.5 m | Mars |
| 6 | Narrow Bay | 30 | F W M A G | bay 3 | none | Mars |
| 7 | Low Power | 28 | F W M A G | 1 motor | none | Mars |
| 8 | Dune Sea | 40 | F W M A G | none | none | Mars |
| 9 | Twin Crevasses | 44 | F W M A G | none | 2 × 3.5 m | Mars |
| 10 | Scree Slope | 40 | F W M A G | 3 motors | none | Mars |
| 11 | Frosted Dunes | 40 | F W M A G | bay 4 | none | Mars |
| 12 | Black Ice | 32 | F W M A G | 6 parts | none | Mars |
| 13 | Ice Shelf | 44 | F W M A G | none | 2 × 3.5 m | Mars |
| 14 | Long Haul | 34 | F W M A G | 2 motors | none | Mars |
| 15 | Low Sun | 34 | F W M A G | 2 motors | none | Mars |
| 16 | Knife Ridge | 34 | F W M A G | bay 4 | none | Mars |
| 17 | Thin Air | 30 | F W M A G | 5 parts | none | Mars |
| 18 | Crevasse Ridge | 44 | F W M A G | none | 2 × 3.5 m | Mars |
| 19 | Last Light | 40 | F W M A G | bay 4 | none | Mars |
| 20 | The Summit | 48 | F W M A G | none | 1 × 3.5 m | Mars |
| 21 | Stickney Rim | 44 | F W M A G | none | 1 × 3.5 m | Phobos |
| 22 | Deimos Drift | 46 | F W M A G | none | none | Deimos |
| 23 | Tranquility Rilles | 46 | F W M A G | none | 2 × 3.0 m | Moon |

Mission rewards contain only credits and a free expedition retry. The 32 authored daily missions give 4 or 6 credits plus one retry. The five rotation missions give no reward. Nothing in the reward system can grant a part.

### What the parts actually do

All numbers below come from `PartDef`, `SpawnRover`, and `physics/world.go`. Surface friction is also multiplied by the ground material (0.5 on sand, 0.85 on soil, 1.1 on bedrock) and the body's grip factor.

| Part | Cost | Mass units | Radius | Powered | Body grip factor | What it really does |
| --- | ---: | ---: | ---: | --- | ---: | --- |
| Frame | 1 | 1.0 | 0.3 m | No | 0.4 | Cheap connector. Not a wheel, so it drags on the ground. |
| Free wheel | 2 | 1.0 | 0.5 m | No | 1.0 | Rolls; carries weight; no push. |
| Motor wheel | 4 | 1.4 | 0.5 m | Yes | 1.0 | Adds drive. All motors share the same 16 rad/s top speed and 60 rad/s² acceleration. At 0.5 m radius that is about 8 m/s with no load. |
| Navcam mast | 2 | 1.5 | 0.3 m | No | 0.4 | Exactly one is required. Its x position triggers the finish. Touching the ground counts as damage. |
| Grip motor | 6 | 1.7 | 0.5 m | Yes | 1.5 | Same drive speed and acceleration as a Motor wheel; 50% more tyre grip; 0.3 more mass and 2 more credits. |

The tray shows cost and a one-line role, and the guide gives two sentences. It does not show mass, radius, grip, top speed, or acceleration. The Grip motor and Motor wheel use nearly the same picture (the Grip motor adds a green ring) and use the same icon.

There is also a small count inconsistency: the mast tile badge shows 0 once a mast exists, but selecting the mast still moves it.

### Why this does not meet the goal

- A designer cannot say "this level offers two free wheels, one motor, frames, and no Grip motor." They can only tune credits and total caps.
- A player cannot see the mission's kit before or during the build beyond the tray and the single lander-rule line.
- The three wheel types sit on one line: cheap and weak, middle, expensive and strong. Because budgets are generous, the Grip motor is usually the right choice when traction matters. There is no speed-versus-grip trade-off because both motors have identical drive limits.
- Special and daily missions have no way to give a part.

### Recommended model

Use two separate ideas:

1. **Mission kit:** an explicit list of parts and counts available in that level, for example `{"frame": 6, "wheel": 2, "motor": 1, "mast": 1}`. Zero or absence means the part is not offered. Credits remain a second limit. The bay, parts guide, and mission card all read the same kit. Show locked parts greyed out with "Not on this lander" only if that helps teach; otherwise hide them.
2. **Player unlocks:** `Progress` stores unlocked part keys. Missions can lend a part through their kit even if it is not unlocked yet. Special and daily missions award an unlock key, not just credits. A first clear unlocks the part; repeats can give credits or cosmetic rewards.

Show the real numbers on each part card: cost, mass, size, grip, drive speed, and any special ability. When a part is selected, show the change from the current design ("+0.3 mass, +50% grip, +2 credits"). Give each wheel a distinct job. For example, keep the Free wheel cheap and light, make the Motor wheel the speed choice, and make the Grip motor slower or heavier so it is a real trade-off. Do not add more wheels that differ only in a hidden multiplier.

## 5. The star system rewards a tall mast

### Current rules

`Run.Stars()` gives:

- 1 star: finish.
- 2 stars: finish and collect all samples.
- 3 stars: finish, collect all samples, and finish at or under par.

The third star is locked behind the second: a fast run with two samples still gets one star.

Samples are not placed by a level author. Every level gets three at 30%, 55%, and 80% of its length, at heights 1.4 m, **3.2 m**, and 1.4 m above the terrain (`game/level.go:411`). The comment says the high one "rewards a taller rover."

Two more rules make height stronger than intended:

- Any body collects a sample: wheel, frame, or mast (`Run.Step`). The pick-up distance is the 0.9 m sample radius plus the body radius.
- The finish triggers when the mast crosses the goal line, not when the rover body reaches it (`game/run.go:278`).

### Measured effect

On the parent commit, with the same pilot and the Mission 1 rules:

| Design | Legal? | Cost | Parts | Outcome | Samples | Stars |
| --- | --- | ---: | ---: | --- | ---: | ---: |
| Starter rover, full throttle | Yes | 11 | 6 | Finish, 24.6 s | 2/3 | 1 |
| Starter rover, steady throttle | Yes | 11 | 6 | Finish, 25.0 s | 2/3 | 1 |
| Starter rover with two frames under the mast, full throttle | Yes | 13 | 8 | Finish, 20.9 s | **3/3** | **2** |
| Same tall starter, steady throttle | Yes | 13 | 8 | Finish, 21.6 s | **3/3** | **2** |

Par is 15 s, so neither run earns the time star. Two extra frames cost 2 credits and turn the sample star into a height check.

In a wider paired probe on the parent commit, two legal versions of a low three-column rover differ only by frames under the mast (level 7 is left out because it allows only one motor). With the steady pilot, the low rover won 8 levels for 9 stars and 17 samples; the tall version won 10 levels for 15 stars and 25 samples, with five 3-sample wins instead of one. Tall rovers did worse at full throttle (6 wins versus 11) because they tip more and are slower. So a tall rover is not a universal win button, but it gets the sample star cheaply whenever it finishes.

### Recommended changes

1. **Stop using the mast as a pickup magnet and finish marker.** Collect samples with the rover body's centre or a dedicated body point (wheel contact for ground samples). Trigger the finish when the centre of mass or the whole base crosses the line. The mast should be the camera, not the player's reach.
2. **Make the three stars independent and visible.** A simple, legible set is:
   - Star 1: reach the finish.
   - Star 2: complete the mission goal: collect the authored samples, rescue the target, or land the required stunts.
   - Star 3: finish at or under par.
   The par star no longer depends on collecting every sample. Independent stars need a little more UI and save data than one count, but they remove the current coupling and let each level test a clear skill.
3. **Let the author place samples and set their height.** Put normal samples 0.8–1.2 m above the driving line. Put a "jump sample" over a ramp arc, not at a fixed 3.2 m for every level. If a tall-rover sample is deliberate, make it an optional bonus and label it as a high sample; never make height the default route to a star.
4. **Store objective progress, not only a star count.** `LevelProgress` and `hm_runs` store only `stars` (and best time/score). Store earned objective bits, best metrics, and a rules version so old stars can be kept after the change. Update `CheckRun`, `runcheck`, and the replay tests to verify the new rules.
5. **Add a regression test:** raising the mast alone must not add a star on any level that does not explicitly declare a high-sample objective.

## 6. Level editor and level system

### What exists now

There are two unrelated editors:

- `engine/editor.go`: a live inspector opened with F1/backtick. It selects, moves, hides, and deletes scene objects for one session. It saves nothing.
- `game/scene_level_editor.go`: the "Level editor" opened from a button on the map. It reuses the drive scene as a frozen viewport and draws its own toolbar and side panels.

The second one is already visible to all players from the campaign map.

What it can do:

- Load a campaign level from a list.
- Change body, biome, length by ±10 m, and seed by ±1.
- Add, select, drag, and delete ramps. Change ramp rise and run.
- Add, select, drag, and delete a terrain feature; the feature is always a dune.
- Save a draft into browser storage.
- Play the draft with a fixed Starter rover.

What it cannot do:

- Edit terrain shape, surface material, rough mix, hill, traction, credits, par, gaps, lander rules, stunt rules, start, finish, samples, or names. New levels are always called "Untitled level".
- Choose a feature type other than dune. Width and height of a feature cannot be changed.
- Undo, redo, copy, paste, box-select, zoom to fit, or type a numeric value.
- Import or export a file.
- Load a saved draft or list saved drafts.
- Playtest with the intended rover or from a chosen point.
- Validate the edited level against the game's level rules.

### Concrete defects in the current editor

1. **Save is a dead end.** `save()` writes a draft under `hm_level_draft_<id>` and updates an index under `hm_level_drafts`. No code ever reads those draft keys back. Only the index is read, and only to append an ID. After a reload, saved drafts cannot be opened.
2. **Drafts cannot become level files.** The draft type `levelDraft` uses a fixed array for `mix`, drops `blurb`, gaps, lander rules, stunts, and gravity, and adds `daily`, `date`, and `title` fields that the level parser rejects. `Ramp` and `TerrainFeature` have no JSON tags, so they save with capitalised keys, while the parser requires lowercase keys. `ParseLevel` rejects saved drafts as written.
3. **Level and object click areas overlap.** Only levels 1–12 are drawn, because drawing stops at y = 278. Clicks in the left dock from y = 92 to y = 459 still load a level. Blank space below the drawn list therefore loads undrawn levels 13–23. Worse, the same area covers the GAME OBJECTS list: clicking "Terrain" or the first several object rows loads a level instead of selecting the object. Only object rows at y = 460 or lower remain clickable.
4. **Long object lists are clipped.** The object hierarchy stops at y = 501, so with many ramps and features some rows are unreachable.
5. **New and Daily are clones, not blanks.** Both copy Mission 1 ("Gale Warm-up"), then clear only ramps, features, and the name. Daily just forces the ice biome. Draft IDs come from the clock in seconds and can collide.
6. **Draft runs cannot count.** "Play" builds the draft, then the result flow emits a normal run with the draft's 900000-series level ID. The server's `CheckRun` calls `GetLevel`, which only knows campaign, mission, and daily IDs. A draft level is rejected as unknown.
7. **Contract failures.** The map's editor button is 108×38 px and its scene type is missing from the contract test. The editor also hard-codes 960×540 panel positions and small click targets instead of using the game's pin and overscan layout helpers.

### The terrain and level model behind it

`LevelDef` is a recipe for a generator, not a level document. To build a level, `BuildLevel` currently:

- Samples one centre row from TakeOn's generated terrain, scales it to `hill`, and applies a start/end envelope.
- Splits the course into eight random material stretches from the `mix` weights. The first is always soil and the last is bedrock. Material classes are not tied to the terrain shape or the biome art.
- Adds sand ripples and random rock bumps by material.
- Adds placed crater, dune, bank, or quicksand profiles.
- Cuts evenly spaced crevasses at computed positions, not authored positions.
- Adds launch ramps last.
- Places three samples at fixed fractions and fixed heights; the goal is always at `length`.

The campaign uses none of the placed feature or ramp vocabulary: 0 of 23 levels have a feature, ramp, or stunt objective. Those placements exist only in the five reusable rotation missions (11 features and 6 ramps), plus two ramps in one authored mission. Ice is a biome name and a traction multiplier, not a separate surface behaviour.

This model causes three problems for the goals:

- **Fragile authoring.** Changing a seed rerolls the whole course. Changing the generator library or one line of noise moves every hill and can change replays. The latest commit shows this directly. A designer cannot deliberately place a crest, landing, material patch, sample, or gap.
- **No shared format.** The editor, play mode, server verification, and level files should all use one document. Today they use `levelFile`, `levelDraft`, `LevelDef`, and a level built at runtime. Only `levelFile` validates.
- **No room for wacky set pieces.** The physics only collides circles against one heightfield. There are no platforms, boxes, breakable blocks, loops, moving objects, or collision with placed props. Crevasse walls are real, very steep heightfield drop segments, but the world has no arbitrary vertical or overhead collision shapes. The heightfield is fine for rolling terrain, but it cannot express many vehicle-game obstacles.

Separately, the content model has four ID schemes: campaign IDs 1–23, authored missions 101–132, rotation missions 201–205, and date-derived IDs of 100,000,000 + YYYYMMDD. `GetLevel` has three lookup paths. There are two daily systems (rotation and authored files) with different reward rules. This is unnecessary complexity for what should be one mission catalog.

### Recommended editor and level architecture

Build the replacement around one versioned level document. A rough shape, not final code:

```text
Level
  schema_version, id, title, blurb, body, theme
  rules
    credits, parts_kit {part: count}, par, objectives[], star_rules
  world
    terrain geometry (authored control points or segments)
    surfaces / zones (friction, drag, ice, dust, low gravity, ...)
    placed objects (ramps, kickers, craters, quicksand, platforms, hazards)
    markers (start, finish, samples, checkpoints)
  presentation
    sky, ground tint, decoration (cosmetic; no gameplay effect)
```

Rules for this format:

- The runtime plays the document directly. A seed or generator is a tool that fills in parts of the document; it is not the identity of the level.
- The editor, local data files, export/import, server validation, and replay check share one schema and one validator.
- Gameplay fields are hashed into a level hash. Cosmetic edits do not invalidate runs. A schema version and physics version travel with every published level.
- Keep the current strict JSON parsing, startup validation, and golden tests. Replace the recipe structs with the new document instead of adding a fourth schema.

Editor v1, for development:

1. Use a dedicated editor scene with a clean viewport, not the drive scene with panels drawn over it.
2. Add a terrain/object palette, layers, a scrollable hierarchy, and a property inspector with typed fields.
3. Support pan, zoom, snap, drag, multi-select, copy/paste, delete, undo, and redo.
4. Save and open drafts from a visible list. Autosave. Export and import the level JSON.
5. Add a "Playtest" button that builds the intended rover kit and starts from the beginning or a checkpoint. Reset is instant.
6. Add a validation panel that runs the same validator as `go test`. It must catch impossible ramps, overlapping gaps, out-of-bounds objects, missing objectives, and unusable kits.
7. For development, add a command that writes a validated level JSON into `game/data/levels/` and runs the balance and golden checks. This closes the loop from editor to repository without hand-editing Go or JSON.

Sharing, later:

- Treat published player levels as immutable snapshots. Store the canonical document and its hash. Editing makes version n+1.
- Validate on the server with the same Go validator. Put hard limits on object counts, file size, and names.
- Add reports, blocking, and a featured/curated list before an open browse list. Start with a small allowlist or review queue if the audience is small.
- Give each shared level its own leaderboard. Keep player-made levels out of the global campaign leaderboard until there is a clear rule.
- Extend `runcheck.CheckRun` and `hm_runs` to resolve a level by snapshot or hash. Today `CheckRun` only calls `GetLevel(id)`, and the leaderboard view sums each player's best winning score for every level ID. Custom levels would mix into the global total unless that view excludes them.
- Only support active gameplay parts whose inputs are recorded. `InputRecorder` currently records only throttle and lean; active triggers (bomb, parachute release) need action bits in the recorded input before custom levels can be verified.

Terrain choice for the wacky-vehicle goal:

- Keep the heightfield for the ground while levels only need rolling terrain, ramps, gaps, and surface zones.
- Add a small set of placed collision shapes (platforms, blocks, breakable pieces) and surface zones to the physics. That unlocks most vehicle-game obstacles without replacing the solver.
- Switch the ground collision to segments or polygons only if you need loops, caves, overhangs, or vertical faces. Decide this before building the editor's terrain tools, because it changes the data model.
- Do not commit to many surface names until each has a real behaviour: ice needs low traction and maybe sliding; dust needs drag; quicksand needs drag plus slowdown; low gravity needs lighter parts, anchors, or lift; Phobos and Deimos currently use stylised gravity far above their real values.

## 7. What balloons, parachutes, and bombs need

These parts are a good fit for the game, but the current part and physics model cannot express them. A `PartDef` only sets cost, mass, radius, wheel, motor, colour, and text. `Body` adds friction, wheel angle, motor throttle, and contact state. The world adds gravity, one global linear air damping, and contact friction and drag. All rover joints are fixed-distance constraints that only `Scrap` removes.

| Part | Needed behaviour | Required engine work |
| --- | --- | --- |
| Balloon | Upward lift, air drag, tether to the frame, blow-away or pop rule | Per-body lift and air drag; a light tether constraint; mass and centre-of-mass tuning. |
| Parachute | Deploy state, high air drag, soft landing, pack/unpack or one-use rule | Per-body drag while deployed; a trigger or automatic deploy rule; state saved in the run. |
| Bomb | Trigger, blast radius, impulse to nearby bodies, break weak joints, possibly destroy terrain or blocks | Active trigger input; radial impulse; breakable constraints; collision shapes for targets if they are added. |

Also needed before shipping them:

- A behaviour hook that runs in `Run.Step` at fixed steps, in the deterministic order the server can replay. Do not put gameplay effects in the scene drawing code.
- Input recording for triggers. Today `InputRecorder.Next` stores one byte each for throttle and lean. Add action bits, keep the log bounded, and update `Replay`, `CheckRun`, and `hm_runs.inputs` limits.
- Golden replay tests for each new part. A bomb or balloon must behave the same in the browser and on the server.
- A reward model: `Reward` gets unlock keys, and `Progress` gets an unlocked-parts set. Special missions can teach a part; daily missions can unlock it on first clear. Lend parts through a mission kit when the lesson needs them without waiting for the unlock.
- A judge on scope: if every new part needs physics code, plan a small number of reusable behaviours (lift, drag, impulse, breakable, trigger) and build parts from them.

## 8. Code health and bloat

### Size

About 16,700 lines of Go: roughly 12,300 production and 4,500 test lines. Web, test, and script code adds about 1,250 lines. The `game` package is 9,839 production lines and 3,982 test lines across 48 production files and 32 test files.

| Package | Production lines | Test lines |
| --- | ---: | ---: |
| `engine` | 1,028 | 298 |
| `physics` | 318 | 111 |
| `game` | 9,839 | 3,982 |
| `client` | 516 | 0 |
| `runcheck` | 44 | 94 |
| `migrations` | 191 | 0 |
| `cmd` | 317 | 0 |

The test lines are not bloat. They found the terrain regression.

### Where the clutter is

- **Very large scene functions.** `scene_build.go` is 1,066 lines, with a 755-line `buildScene`. `levelEditorScene` is 482 lines inside the 525-line editor file. `runScene`, `resultScene`, `mapScene`, and `menuScene` are 231–319 lines each. These functions combine input handling, game rules, layout, drawing, analytics, and state saving in one place.
- **Two editors with overlapping purpose.** The engine inspector and the level editor both claim the word editor and both select and drag things. The engine one is a useful dev tool; the level editor needs a separate data model, not more overlays in the drive scene.
- **Half-retired features still wired into live rules.** The review scene is not registered, but review labels still load and can add credits to the live build budget, and review submission code and tests remain. Shape school is archived, yet lesson branches remain inside the build, run, and result scenes. Style sheet tests remain. Each adds conditions that future changes must preserve.
- **Repeated content paths.** Two daily systems, four ID spaces, and four level-related structs (`levelFile`, `levelDraft`, `LevelDef`, generated `Level`) make simple questions like "what is in this level?" hard to answer.
- **Stale docs.** `docs/TERRAIN_AUDIT.md` still describes three summed sines and recommends a future ramp primitive; both are now out of date after the TakeOn swap and the editor commit.

### Verdict

This is not a codebase that needs a rewrite. `engine` and `physics` are compact. `runcheck` is small. The JSON loading, strict validation, terrain hashes, and replay tests are exactly the right safety net for an editor and shared levels.

The domain model for levels, parts, stars, and progression is what needs replacing. Do that with a new versioned level document and explicit kits, then delete or isolate the old paths before adding content. In parallel, prune rather than reorganise: remove archived features from live rules, split `scene_build` into state, tray, guide, test-drop, and drawing files when touching it, and keep one level schema.

## 9. Recommended order of work

| Phase | Goal | Work | Done when |
| --- | --- | --- | --- |
| **0. Repair** | Make the game playable again | **Default:** revert the terrain part of `541ddbf`; revisit TakeOn later as an editor tool, not a runtime dependency. Fix the editor button size and scene contract entry. Add daily missions from 22 December. | `go test ./...` passes; the starter wins Mission 1; every campaign level, mission, and rotation map has a legal winning rover; daily content has a runway. |
| **1. Rules** | Make parts, stars, and difficulty clear | Use the kit, unlock, stats, and reward designs in Sections 4 and 5. Use independent stars and stop the mast from collecting samples or triggering the finish. Add objective-level progress, rules versioning, and the campaign balance report. | Every part limit comes from level data; no star can be gained by mast height alone; balance and tests run for every level. |
| **2. Foundations** | Replace the recipe model and prototype editor | Build the versioned level document, shared validator, and editor v1 from Section 6. Import the existing levels and missions. Add dev export into the repository and a real Playtest button. Use the editor to add features and obstacles to campaign levels. | One edit–save–reload–playtest–validate–test loop works for every level; saved drafts match level files; old recipe and draft formats are retired. |
| **3. Vehicles** | Add the ludicrous parts | Add the reusable behaviours in Section 7: lift, air drag, triggers, impulses, and breakable joints. Extend recorded inputs and replay checks. Ship Balloon, Parachute, and Bomb one at a time, each with a teaching mission and unlock. | Each new part has a special mission, an unlock path, and a server-verified replay; surface behaviours are distinct. |
| **4. Growth** | Sharing and a full campaign | Add server-validated level snapshots, moderation, discovery, and per-level leaderboards. Resolve custom levels by hash in `CheckRun`. Build the roughly 44-level campaign described in Section 3 with the editor. | Players can publish and play shared levels; first full campaign ships on the editor pipeline, not on hand-tuned seeds. |

Do not do these:

- Do not build sharing on the 900000-series draft IDs or the current seed-based format.
- Do not add parts that need new physics as extra rows in `Parts` alone.
- Do not rewrite `engine` or `physics`; keep the deterministic solver and its replay tests.
- Do not add many campaign levels by hand-tuning generator seeds. Use the editor, validator, and balance report.

## 10. Evidence and limits

- Full suite on `541ddbf`: `go test ./...` with Go 1.27.5. Result: `engine` and `physics` pass; `game` (19 tests) and `runcheck` (1 test) fail. Logs are reproducible with the commands above.
- Parent comparison: targeted tests `TestStarterFinishesLevel1`, `TestEveryLevelBeatable`, `TestNoSingleDesignClearsEveryLevel`, `TestLevelTerrainGolden`, and `TestCrevasseNeedsALongRover` all pass on `8cff741`.
- Balance probe: run on `8cff741`, because `541ddbf` cannot produce valid campaign results. Sixty seeded designs from `GenerateDesigns(60, 7)`, both built-in pilots, base credits and all lander rules. Tall-rover probe compared paired designs that differ only by frame stack and mast height. These are scripted runs, not player data.
- Not checked: browser or phone rendering, audio, performance on a phone, real touch feel, real player win rates, and the live backend.

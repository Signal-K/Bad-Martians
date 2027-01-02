# January 2 canonical source recovery

Review-only reconciliation. No production/default branch, deployment workflow, mission dates, campaign levels or expedition scope were changed.

## Provenance

- Production was independently read at `https://martians.playlandnam.space/missions.json`, build `23631c9`. The live `game.wasm` SHA256 `644b42fbccfacc09b7f69de192dea11d7cca6d8cb4b99a26cdf23a52ec4fdec7` matched the exact archived candidate binary. Recovered 262-file source tree: [4319ef8](https://github.com/Signal-K/Bad-Martians/commit/4319ef8f190309caee06fd1d0c8598832f9c1beb), archive SHA256 `2b35b7c4ea9c2e284674bb389cbb19b1e26b4545be8c22edc16898b76ea92f14`.
- Recovered exact 325-file tested editor-retirement tree: [80c05f1](https://github.com/Signal-K/Bad-Martians/commit/80c05f1896c53893631b81cd3871c136a8d1b34a), archive SHA256 `41c3b8352c2f560a7e7796cb220ffc220185399425fa990743e3ab2c87566978`, no-backend guest WASM SHA256 `d84078d9dee134bb8ae56acc69d6cc131908d95c04e4c0645c201e9257ce9d15`.
- [93d1172](https://github.com/Signal-K/Bad-Martians/commit/93d1172aa83da633f107e9415610852dece99d37) restores three exact local PocketBase framework files from 4b57cad; all 327 blob paths, SHA values and modes read back correctly. Campaign (23 levels) and daily content (45 missions through Jan 3) byte-identical to recovered live source. Preserve TakeOn internal editing and legacy draft bytes; player-facing custom editor remains retired.

## Verification

Fresh exact archived guest binary test, Chromium actual touch/keyboard journey: portrait Mission 1 80m, 29.5s, 3/3 samples, score 962; landscape Mission 2 100m, 21.5s, 3/3 samples, score 1239. First and settled debriefs matched. Normal reload retained Map C 2/23; old player-editor URL and generic standalone editor request safely fell back, legacy synthetic draft bytes unchanged, 14 registered scenes, no page errors.

TakeOn compiler --check (23 linked runtime levels), web host/progress JS syntax and cross-device campaign progress sync test pass. Full fresh Go compile/test unavailable: no language Go compiler in current environment. Previous exact editor archive contains full Go/browser verification proof. Existing synthetic `tests/sync/progress.cjs:70` fails because it expects spent free retry count 1 while both deployed and recovered host implementation retains legacy max 2. Kept unchanged. This is a pre-existing legacy-accounting issue; decide separately after economy direction.

## PR #21

[Add daily mission briefings and world palettes](https://github.com/Signal-K/Bad-Martians/pull/21), original head [b59172465fc12b9a6d0edc415184254f6a2a9e9d](https://github.com/Signal-K/Bad-Martians/commit/b59172465fc12b9a6d0edc415184254f6a2a9e9d); branch `106336206/daily-mission-briefings-locations` remains intact. Original visual regression blob `82d693c0998a1cb8dfcb1142881c0b133323f005` is preserved in that history. The legacy test expected a Dec 6 Venus/heavy-world mission with ID 120261206 and a single briefing click; actual authored Dec 6 is Crater floor (ID 117) and the current briefing has three frames. Current content/art must not be overwritten with the stale branch. Retain its palette/Venus art and terrain variation intent for the upcoming campaign/daily design review; no new missions yet. Do not close or merge this PR until unique content intent is decided.

The adapted `tests/visual/daily-recovery.py` uses existing Jan 1 Morning slopes (ID143) in the recovered game. Fresh actual browser execution passed: Map C header → calendar → three briefing frames → build six real connected parts → launch and drive → 2-star result, 27.225s, score1051, objective bits3 → stable date-specific completion saved under Jan 1, late Jan 2 → Back to Daily Missions, no page errors. No player or account data used. The test also includes isolated-host guard and older-date calendar navigation for future runs.

Run using Python Playwright and a real Chromium executable, against a locally built **no-backend guest** distribution (empty API and analytics key):

```sh
HM_POSTHOG_KEY=off scripts/build-dist.sh
CHROMIUM_PATH=/path/to/chromium python3 tests/visual/daily-recovery.py dist test-results/visual/daily-recovery
```

No new deploy, production sync or physical-device test was performed. Authenticated play remains unverified in this pass.

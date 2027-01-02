# HM release gate (review candidate)

This is a proposal on the canonical recovery review branch, not an applied production policy. Neither the default branch nor production has changed.

## Rules

- A normal branch push builds/tests the exact event commit and seals its artifact; it does not upload or promote a Cloudflare version. A push deletion (including GitHub's default-ref fallback on deleted branches), tag, nonmatching event-after SHA, or pull-request/schedule event cannot deploy.
- A preview or production publication is an explicit manual dispatch specifying a full 40-character SHA matching the selected ref and checked-out tree.
- Production additionally requires the default branch, a separately maintained repository variable HM_AUTHORIZED_RELEASE_SHA equal to the exact commit SHA, explicit current live build identity, the hm-production environment, verified artifact checksums, and a final live identity + WASM byte comparison. A stale source/build mismatch is an error, not an automatic fallback.
- The scheduled daily workflow continues at 00:05 UTC. It validates the unchanged authored runway and checks public live daily availability. It is monitor-only: no Cloudflare credentials, build, deployment, or schedule/content changes.
- Current production source was recovered as archived commit 4319ef8; live WASM hash matches the original 23631c9 archive. Preserve that identity until candidate approval.

## Administrative activation gate (must be completed before deleting branch refs)

After the candidate passes and the owner approves a future default-branch merge, configure protected GitHub Environments:

1. hm-production: only the default branch is permitted; require the owner/maintainer as reviewer without approval bypass. Store the production Cloudflare credentials as environment secrets, NOT repository-wide secrets. Restrict any other release workflows that use them.
2. hm-preview: restrict to approved review branches and independent approval. Ideally use separate Cloudflare preview Worker/account-scoped credentials rather than a token able to promote the production Worker. Until this is established, do not dispatch previews with a broad production token.
3. Remove repository-wide Cloudflare write credentials only after verifying both environments and reviewing other consumers; stale archived branches must not retain a route to these secrets. The workflow code alone does not neutralize older refs that still contain old deployment workflow definitions.
4. Set HM_AUTHORIZED_RELEASE_SHA only to a verified release SHA. Keep it empty by default, clear/change it after promotion, and record the current public manifest build identity separately.
5. Verify active immutable preview links and TakeOn authoring dependencies; only then prune ancestors/aliases proven code-safe. This candidate has not altered/deleted refs or touched production.

These admin settings are intentionally not applied in this review. GitHub connector does not expose environment configuration/secret change or ref deletion. They are explicit activation blockers, not implied completed controls.

## Test-only legacy reconciliation

Current Go contract TestDailyCompletionDoesNotAwardRetryOrConsumeLegacyCount proves legacy retry counts remain unchanged even after a failed retry with zero credits; no active runtime increments/decrements FreeRetries. Daily rewards now record completion, not new retries. Corrected the obsolete JavaScript sync test to expect preserved historical max count instead of spending a retry. No runtime/accounting/game-content code changed.

Current restore normalizes a new account to an empty progress object. Replaced obsolete null assertion with checking all player progress fields remain empty, credits/retries are zero, unlocked parts empty and new account signed in. This is stronger isolation evidence; all existing tests for sign-out, reconnect, progress merging and guest adoption still run.

Prior fresh exact guest browser proof: portrait/landscape campaign play, reload, legacy editor draft preservation and real Jan1 dated daily completion all passed. No new terrain/calendar/content decisions.

## CI fixture drift corrected

Initial full candidate CI found two existing test-only failures: a stale prerecorded level-2 drive was rejected by the correct replay verifier; a historical docs-only TakeOn terrain-regeneration example was included in go test ./... despite needing its separate pinned module. The smoke test now generates two honest current level-2 claims with equal objectives and distinct scores (using the same quantized input recorder and actual level); server HTTP hooks independently validate them and still reject forged scores or missing drives. Existing valid legacy level-1 replay, account/label isolation and best-per-level leaderboard assertions retained. On subsequent CI 53258148030, disposable PocketBase backend smoke passed. The historical Go example retains its exact code with a standalone ignore build constraint, rather than adding an undocumented dependency to the game module. No game code or authored content changed.

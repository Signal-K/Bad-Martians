# Local shared Star Sailors backend (HM)

The optional standalone HM PocketBase is still useful for isolated simulation tests, but is not the shared production contract. The real shared hub (tickets-please) owns users and HM verified run/save collections; the separate TakeOn spoke owns TakeOn rover/module data. Never mix these migrations in one database. Central package pinned to TakeOn commit 8a5b6fc83606c91e80c7ec087c0421fc32fb9bee; the script and lock are fetched by immutable commit and independently checked against SHA-256.

```sh
python3 scripts/local-pocketbase.py pull --hub-checkout /path/to/tickets-please
python3 scripts/local-pocketbase.py verify
python3 scripts/local-pocketbase.py compose
docker compose -f .local-pb/compose.json up --build
# in a separate terminal, build the real HM web client:
python3 scripts/local-pocketbase.py build-game
python3 -m http.server 8096 --bind 127.0.0.1 --directory dist
```

Use http://127.0.0.1:8096/ for the game. The build targets the local hub explicitly, disables Clerk and PostHog, and does not fall back to production. Use a synthetic local password user created in local PB admin, or the actual hub local-dev auth path if explicitly enabled in a separate isolated configuration. The central tool creates only source and manifests; Docker starts isolated volumes, not live production data. Local workspace directories are ignored. Full authenticated gameplay is the acceptance gate when the private hub checkout and Docker are available.

For migration-only spoke rehearsal, use both `pull --spoke-only` and `verify --spoke-only`; this is not a complete HM backend. Existing `make run` still runs the standalone server, and must not be run at the same time as the shared hub on port 8090. Do not remove volumes or replace active local data when upgrading; use a fresh checkout/bundle and explicit migration testing.

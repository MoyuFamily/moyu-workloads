# chatgpt2api on kb13

The workload uses upstream chatgpt2api v2.1.0, commit
`d26fcb98ea0f15b73ef19ac753bacf0344ce33b2`, on linux/arm64. The Compose
image is pinned to the official multi-platform digest. The Artifact contains
the upstream server rebuilt with `upstream-v2.1.0.patch` and `migrate.go`.

Build the Artifact source directory from an upstream Git checkout and package
it with the standard MOYUWORK1 pipeline:

```sh
sh workloads/chatgpt2api/build.sh /path/to/chatgpt2api /tmp/chatgpt2api-release
```

The tested build uses Go 1.26.11. Include `compose.yaml`, `bootstrap.sh`,
`health.py`, `chatgpt2api`, and `web/**` in the Build Contract. Runtime is
Compose, and the health command is `python3 health.py`.

The service binds `127.0.0.1:8320` and is exposed through the existing kb13
Cloudflare Tunnel. Fleet supplies `CHATGPT2API_AUTH_KEY` from its private
secret store and `CHATGPT2API_BASE_URL` for generated image URLs.

The first v2 start snapshots the v1 `config.json` and complete `data/` tree
inside the workload's persistent directory. It converts the supported settings,
accounts, hashed user keys, CPA pools, image index, tasks, and logs into a
temporary SQLite database, then atomically installs the database after closing
it. Subsequent starts reuse the database. The original JSON files and snapshot
remain on the persistent volume. Legacy image task IDs are mapped to v2 IDs in
`data/.moyu-v1-task-ids.json`.

The patch accepts old hashed keys without treating their hashes as credentials,
keeps the existing image model names, `/health` endpoint and infinite canvas
link, and preserves the v1 log retention behavior. Upstream v2 uses numeric task
IDs and a new task API. Unsupported v1 settings remain available in the snapshot.

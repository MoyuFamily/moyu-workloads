# chatgpt2api on kb13

This Compose source uses the official [chatgpt2api](https://github.com/basketikun/chatgpt2api)
v2.1.0 image, corresponding to upstream commit
`d26fcb98ea0f15b73ef19ac753bacf0344ce33b2`. `compose.yaml` pins the official
multi-platform image digest and selects `linux/arm64`. The container runs the
image's `/app/chatgpt2api` and its bundled web assets, without an upstream source
patch, an application rebuild, or an Artifact-supplied binary.

For the MOYUWORK1 Build Contract include only `compose.yaml`, `bootstrap.sh`,
and `health.py`. The runtime is `compose`, with an immutable image lock for
service `app`; the health command is `python3 health.py`. The health command
requests host loopback `/version`, parses JSON, and requires `version` to equal
`2.1.0`. It does not verify account availability or API generation. Replace any
previous Build Contract that included the patched binary or `web/**`.

The service binds `127.0.0.1:8320` and uses the existing kb13 Cloudflare Tunnel.
Fleet supplies `CHATGPT2API_AUTH_KEY` through its private secret store. Official
v2.1.0 does not read `CHATGPT2API_BASE_URL`; configure the intended `base_url`
in the existing persistent `config.yaml` for generated image links, or use the
official image storage public URL setting where appropriate.

The patched `/health` JSON endpoint is absent from the official application.
An unknown GET path can return the web application's HTML with HTTP 200, so it
is not a reliable health check. The existing Fleet exposure's `healthPath` is
`/health`; coordinate changing it to `/version` in Fleet before rollout. That
instance configuration change requires the normal Host convergence path, not
an Artifact-only fast update.

## Existing state and retention

This Artifact is for the existing v2 deployment only. The manager mounts the
stable workload directory at `/moyu/workload`; `bootstrap.sh` links its
`config.yaml` and `data/` to `/app/config.yaml` and `/app/data`. It requires a
nonempty regular config and `data/chatgpt2api.db` before modifying `/app` or
starting the server. `DATABASE_URL` must be unset, empty, or the default
`sqlite:///data/chatgpt2api.db`. These checks do not validate SQLite integrity,
schema, or key conversion. A missing or empty file stops startup; it is not
created, restored, or migrated automatically.

The existing user keys were converted in place to the official format before
this change. The stock application does not support the old patched hashed-key
format, and this Artifact neither converts nor verifies keys. The old v1 JSON
state is not imported, and no v1 snapshot or v1-to-v2 data conversion is made.
Use a verified existing v2 configuration and database. Official SQLite startup
may add missing tables and columns, and marks interrupted tasks as failed; it
is not a general migration or downgrade guarantee. Keep a consistent backup of
the full persistent `config.yaml` and `data/` before rollout, including SQLite
WAL state: stop the workload or use SQLite's backup API. Protect those backups
as sensitive data.

The unmodified upstream scheduler runs cleanup on startup and every 30 minutes.
It removes old local image files, finished tasks and results, and logs according
to `image.retention_days` (30 days by default; the existing config may differ).
It also deletes oldest local PNGs when available disk is below
`image.min_free_mb` (500 MiB by default), even if they have not expired. Check
the existing settings and back up anything needed before the first stock start.
The prior patch's log retention, legacy model names, infinite canvas link,
`/health` endpoint, and v1 task-ID compatibility are not provided.

## Image updates

Review upstream release notes and state/schema compatibility, resolve a new
official arm64-capable image digest, and update the pinned image and the version
expected by `health.py` together. Build and validate a new immutable Artifact
with the same three-file contract before publishing it and changing Fleet via
the managed lifecycle. Image and Artifact releases have independent retention;
ensure the chosen image digest remains available. Never assume that a new image
can migrate v1 data or safely reverse a database schema change.

# AI Relay on kb37

Runtime-only Compose source for the unified MOYUWORK1 v2 Artifact pipeline.
The public image is available at `ghcr.io/moyufamily/ai-relay`.

kb37 is `x86_64` (`linux/amd64`). Version `v3.4.1` (commit `acbb880`) uses the
multi-arch image index `ghcr.io/moyufamily/ai-relay@sha256:6f225f6a065b3416140c50790ced7f9d0ede88213bb193350d3434e4a2441b59`.

The Build Contract includes only `compose.yaml` and `health.py`. `README.md`
and `instance.example.yaml` are integration documentation, not runtime payload.
The health command `python3 health.py` probes `http://127.0.0.1:3000/health?liveness=1`
and checks both liveness (`healthy` or `unconfigured`) and persistent disk
storage (`storage == "file"`).

The host runtime mounts stable writable state at `/moyu/workload` owned by
`vpsdeploy` (`999:986`, mode `0700`). `compose.yaml` runs the container as
`${PUID:-999}:${PGID:-986}` so the standalone Next.js server writes
`/moyu/workload/data/kv-store.json` directly without root privileges.

`airelay.moyuday.com` uses the existing kb37 Cloudflare Tunnel with
`healthPath: /api/admin/bootstrap` (returns HTTP 200 both before and after
zero-env first-time key bootstrap, without requiring query parameters).
After deployment, visit `https://airelay.moyuday.com/admin` to initialize and
lock the first-time access key in persistent disk storage.

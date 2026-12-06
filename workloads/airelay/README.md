# AI Relay on kb37

Runtime-only Compose source for the unified MOYUWORK1 v2 Artifact pipeline.
The upstream image is private: `ghcr.io/moyufamily/ai-relay`.

kb37 is `x86_64` (`linux/amd64`). The pinned multi-arch image index for `v3.2.0`
(commit `1595195`) is:
`ghcr.io/moyufamily/ai-relay@sha256:4b30c93c0b2dfa26a2e9271915b9572d0b7a85ae1fc2e98e930d04b7b0dd6dca`.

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

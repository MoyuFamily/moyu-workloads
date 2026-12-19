# Umami on kb18

Use this folder as the Manager source for the MOYUWORK1 v2 Compose workload
`kb18-umami`. Version 3.5.1 includes `compose.yaml`, `database.sh`, `init-db.sh` and
`nginx.conf`. Lock each service to its Compose digest. Check health with
`curl -fsS --max-time 4 http://127.0.0.1:3101/api/heartbeat`.

The existing Tunnel forwards to loopback Nginx, which redirects HTTP and sets
X-Real-IP from CF-Connecting-IP. Only the application reaches both the frontend
and internal database networks. PostgreSQL 17.12 stores state in the project
volume `pgdata`. Keep the workload ID and project name stable across upgrades.
The initialization script creates a database owner with limited privileges and
clears the bootstrap password. Local socket access in the database container
supports administrative dumps and restores.

Provide the three envRefs from the private Fleet secret store. Use independent
32-byte hex values and retain them across releases. Start privately, change the
initial admin password and configure websites before enabling the example
exposure. Back up the database before each release. The deployment repository's
`docs/umami-operations.md` covers the timer, restore verification and upgrades.

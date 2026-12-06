import json
from urllib.request import urlopen

with urlopen("http://127.0.0.1:3000/health?liveness=1", timeout=3) as response:
    report = json.load(response)
if not isinstance(report, dict) or report.get("status") not in {"healthy", "unconfigured"}:
    raise SystemExit("airelay liveness status is invalid")
if report.get("storage") != "file":
    raise SystemExit("airelay storage backend is not file")

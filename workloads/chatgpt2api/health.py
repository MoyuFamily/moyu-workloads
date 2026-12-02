"""Check application availability; an empty account pool is expected initially."""

import json
from urllib.request import urlopen

with urlopen("http://127.0.0.1:8320/health?format=json", timeout=3) as response:
    report = json.load(response)
if report.get("status") != "ok" or report.get("version") != "2.1.0":
    raise SystemExit("chatgpt2api health response is invalid")

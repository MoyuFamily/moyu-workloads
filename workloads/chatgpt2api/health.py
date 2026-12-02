"""Check the stock application's version endpoint on the host loopback."""

import json
from urllib.request import urlopen

with urlopen("http://127.0.0.1:8320/version", timeout=3) as response:
    report = json.load(response)
if not isinstance(report, dict) or report.get("version") != "2.1.0":
    raise SystemExit("chatgpt2api version response is invalid")

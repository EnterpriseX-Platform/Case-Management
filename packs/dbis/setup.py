#!/usr/bin/env python3
"""After the D-BIS pack is imported and published: sets the case number
prefixes (requests DBISREQ, follow-up reports DBISMON) and saves the DGA and the
agency dashboards. The agency dashboard shows only the agency's own cases once
the access policies limit the agency roles to their own organisation. Pass the server and a bearer token, or use development headers.

    CM_URL=https://host/qa CM_TOKEN=... python3 setup.py
    CM_URL=http://127.0.0.1:8080 CM_USER=admin python3 setup.py
"""
import json, os, urllib.request

HERE = os.path.dirname(os.path.abspath(__file__))
URL = os.environ.get("CM_URL", "http://localhost:8080").rstrip("/")


def call(method, path, body=None):
    h = {"Content-Type": "application/json"}
    if os.environ.get("CM_TOKEN"):
        h["Authorization"] = "Bearer " + os.environ["CM_TOKEN"]
    else:
        h["X-User"] = os.environ.get("CM_USER", "admin")
        h["X-Roles"] = os.environ.get("CM_ROLES", "cm:admin,cm:designer,cm:approver,cm:supervisor")
    req = urllib.request.Request(URL + path, method=method, headers=h,
                                 data=None if body is None else json.dumps(body, ensure_ascii=False).encode())
    with urllib.request.urlopen(req) as r:
        return json.loads(r.read() or b"null")


def main():
    for key, prefix in (("dbis-budget-request", "DBISREQ"), ("dbis-monitoring", "DBISMON")):
        p = call("GET", f"/api/processes/{key}")
        p["numberPrefix"] = prefix
        call("PUT", f"/api/processes/{key}", p)
        print("prefix", key, prefix)
    have = {x.get("name"): x["id"] for x in call("GET", "/api/dashboards") or []}
    for name in sorted(os.listdir(os.path.join(HERE, "dashboards"))):
        with open(os.path.join(HERE, "dashboards", name), encoding="utf-8") as f:
            d = json.load(f)
        saved = call("PUT", "/api/dashboards/" + have.get(d["name"], "new"), d)
        print("dashboard", saved["id"], saved["name"])


if __name__ == "__main__":
    main()

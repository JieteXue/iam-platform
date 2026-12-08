#!/usr/bin/env python3
"""Small stdlib load test for the IAM authorization endpoint.

Example:
  python3 scripts/test/loadtest.py --requests 2000 --concurrency 50
  python3 scripts/test/loadtest.py --url https://iam.example.com/api/v1/authorization/check \
      --token "$TOKEN" --platform teaching --action user.manage

No third-party dependencies: one thread pool, per-request latency capture.
"""
from __future__ import annotations

import argparse
import json
import statistics
import sys
import threading
import time
import urllib.error
import urllib.request
from concurrent.futures import ThreadPoolExecutor

ALICE = "a1111111-1111-4111-8111-111111111111"
PROJECT_X = "e1111111-1111-4111-8111-111111111111"


def build_payload(user: str, platform: str, action: str, resource_type: str, resource_id: str) -> bytes:
    return json.dumps({
        "user_id": user,
        "platform": platform,
        "resource": {"type": resource_type, "id": resource_id},
        "action": action,
    }).encode()


def main() -> int:
    ap = argparse.ArgumentParser()
    ap.add_argument("--base", default="http://localhost:8080")
    ap.add_argument("--url", default="", help="full check URL (overrides --base)")
    ap.add_argument("--requests", type=int, default=1000)
    ap.add_argument("--concurrency", type=int, default=32)
    ap.add_argument("--token", default="", help="bearer token for a service client")
    ap.add_argument("--user", default=ALICE)
    ap.add_argument("--platform", default="teaching")
    ap.add_argument("--action", default="user.manage")
    ap.add_argument("--resource-type", default="")
    ap.add_argument("--resource-id", default="")
    ap.add_argument("--expect", choices=["allow", "deny", "any"], default="any")
    args = ap.parse_args()

    url = args.url or f"{args.base.rstrip('/')}/api/v1/authorization/check"
    body = build_payload(args.user, args.platform, args.action, args.resource_type, args.resource_id)
    headers = {"Content-Type": "application/json"}
    if args.token:
        headers["Authorization"] = f"Bearer {args.token}"

    latencies: list[float] = []
    errors = 0
    wrong = 0
    lock = threading.Lock()

    def one() -> None:
        nonlocal errors, wrong
        started = time.perf_counter()
        try:
            req = urllib.request.Request(url, data=body, headers=headers, method="POST")
            with urllib.request.urlopen(req, timeout=10) as res:
                payload = json.loads(res.read())
            elapsed = (time.perf_counter() - started) * 1000
            with lock:
                latencies.append(elapsed)
                if args.expect != "any":
                    allowed = bool(payload.get("allowed"))
                    if allowed != (args.expect == "allow"):
                        wrong += 1
        except (urllib.error.URLError, TimeoutError, ValueError):
            with lock:
                errors += 1
                latencies.append((time.perf_counter() - started) * 1000)

    started = time.perf_counter()
    with ThreadPoolExecutor(max_workers=args.concurrency) as pool:
        for _ in range(args.requests):
            pool.submit(one)
    total = time.perf_counter() - started

    if not latencies:
        print("no requests completed", file=sys.stderr)
        return 1
    latencies.sort()

    def pct(p: float) -> float:
        idx = min(len(latencies) - 1, int(round((p / 100) * (len(latencies) - 1))))
        return latencies[idx]

    print(json.dumps({
        "url": url,
        "requests": args.requests,
        "concurrency": args.concurrency,
        "ok": len(latencies) - errors,
        "errors": errors,
        "unexpected_decisions": wrong,
        "rps": round(args.requests / total, 1),
        "latency_ms": {
            "mean": round(statistics.fmean(latencies), 2),
            "p50": round(pct(50), 2),
            "p95": round(pct(95), 2),
            "p99": round(pct(99), 2),
            "max": round(latencies[-1], 2),
        },
    }, indent=2, ensure_ascii=False))
    return 0 if errors == 0 and wrong == 0 else 2


if __name__ == "__main__":
    raise SystemExit(main())

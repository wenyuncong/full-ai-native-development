"""WP0-6 外部客户端 ①：原始 HTTP 契约接入。

本客户端不使用本仓库 SDK，仅用 Python 标准库 urllib，按
contracts/openapi/kernel-v0.1.yaml 描述的契约调用网关：

  GET  /healthz
  GET  /v1/capabilities
  POST /v1/commands/execute   （一次受治理读调用）

网关地址只通过命令行参数 --base-url 或环境变量 KERNEL_BASE_URL 注入，
程序内不硬编码任何端口；对不同端口运行时零代码改动。

退出码：0 = 三步全部成功且最后一步返回真实 evidence；1 = 失败。
"""

from __future__ import annotations

import argparse
import json
import os
import sys
from typing import Any
from urllib.error import HTTPError, URLError
from urllib.request import Request, urlopen


def resolve_base_url() -> str:
    parser = argparse.ArgumentParser(description="WP0-6 raw HTTP contract client")
    parser.add_argument("--base-url", default=os.environ.get("KERNEL_BASE_URL", ""),
                        help="Gateway base URL (e.g. http://127.0.0.1:PORT). "
                             "Defaults to KERNEL_BASE_URL env.")
    args = parser.parse_args()
    base = (args.base_url or "").strip().rstrip("/")
    if not base.startswith(("http://", "https://")):
        print("ERROR: --base-url or KERNEL_BASE_URL must be an http(s) URL", file=sys.stderr)
        sys.exit(2)
    return base


def do_request(method: str, url: str, body: dict[str, Any] | None = None,
               timeout: float = 15.0) -> tuple[int, str]:
    data = None
    headers = {"Accept": "application/json"}
    if body is not None:
        data = json.dumps(body).encode("utf-8")
        headers["Content-Type"] = "application/json; charset=utf-8"
    req = Request(url, data=data, headers=headers, method=method)
    try:
        with urlopen(req, timeout=timeout) as resp:
            return resp.status, resp.read().decode("utf-8")
    except HTTPError as err:
        return err.code, err.read().decode("utf-8", errors="replace")
    except URLError as err:
        print(f"ERROR: cannot connect to {url}: {err}", file=sys.stderr)
        sys.exit(1)


def main() -> int:
    base = resolve_base_url()
    steps: list[dict[str, Any]] = []

    # 1) GET /healthz
    status, text = do_request("GET", f"{base}/healthz")
    steps.append({"step": "healthz", "method": "GET", "url": f"{base}/healthz",
                  "requestBody": None, "statusCode": status, "responseBody": text})
    if status != 200:
        print(f"FAIL /healthz HTTP {status}: {text}")
        return 1
    print(f"[OK] GET /healthz -> {status} {text.strip()}")

    # 2) GET /v1/capabilities
    status, text = do_request("GET", f"{base}/v1/capabilities")
    steps.append({"step": "capabilities", "method": "GET", "url": f"{base}/v1/capabilities",
                  "requestBody": None, "statusCode": status, "responseBody": text})
    if status != 200:
        print(f"FAIL /v1/capabilities HTTP {status}: {text}")
        return 1
    cap = json.loads(text)
    items = cap.get("items", [])
    print(f"[OK] GET /v1/capabilities -> {status}, {len(items)} capabilities registered")

    # 3) POST /v1/commands/execute —— 一次受治理读调用
    envelope = {
        "command": "aios.runtime.ready.read",
        "idempotencyKey": "wp06-http-contract-ready-1",
        "actor": {
            "subject": "wp06-http-contract-client",
            "tenantId": "local-tenant",
            "roles": ["aios_reader", "developer"],
        },
        "payload": {},
    }
    status, text = do_request("POST", f"{base}/v1/commands/execute", envelope)
    steps.append({"step": "execute", "method": "POST", "url": f"{base}/v1/commands/execute",
                  "requestBody": envelope, "statusCode": status, "responseBody": text})
    if status != 200:
        print(f"FAIL /v1/commands/execute HTTP {status}: {text}")
        return 1
    out = json.loads(text)
    evidence = out.get("evidence") or {}
    if not evidence.get("executionId"):
        print(f"FAIL: response lacks evidence.executionId: {text}")
        return 1
    print(f"[OK] POST /v1/commands/execute -> {status}, "
          f"executionId={evidence.get('executionId')}, "
          f"allowed={evidence.get('policyDecision', {}).get('allowed')}, "
          f"chainSequence={evidence.get('chainSequence')}")

    summary = {
        "mode": "http-contract",
        "baseUrl": base,
        "success": True,
        "command": envelope["command"],
        "httpStatus": status,
        "evidenceSummary": {
            "executionId": evidence.get("executionId"),
            "requestHash": evidence.get("requestHash"),
            "resultHash": evidence.get("resultHash"),
            "chainSequence": evidence.get("chainSequence"),
            "allowed": evidence.get("policyDecision", {}).get("allowed"),
            "targetReference": evidence.get("targetReference"),
        },
        "steps": steps,
    }
    print("---WP06-SUMMARY-JSON---")
    print(json.dumps(summary, ensure_ascii=False, indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main())

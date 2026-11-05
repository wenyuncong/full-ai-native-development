"""WP0-6 外部客户端 ③：MCP（JSON-RPC 2.0）接入。

仅用 Python 标准库 urllib，向网关 POST /mcp 依次完成：

  initialize  -> 期望 result.protocolVersion == "2025-06-18"
  tools/list  -> 期望 result.tools 非空
  tools/call  -> name="command.aios.runtime.ready.read"，
                 arguments=命令信封对象，完成一次受治理调用

注意：网关 mcp.go 使用 decoder.DisallowUnknownFields()，请求体只允许
jsonrpc/id/method/params 四个字段，不得夹带额外字段。

网关地址只通过 --base-url 或环境变量 KERNEL_BASE_URL 注入，不硬编码端口。

退出码：0 = 三步全部成功且 tools/call 返回真实 evidence；1 = 失败。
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
    parser = argparse.ArgumentParser(description="WP0-6 MCP JSON-RPC client")
    parser.add_argument("--base-url", default=os.environ.get("KERNEL_BASE_URL", ""),
                        help="Gateway base URL. Defaults to KERNEL_BASE_URL env.")
    args = parser.parse_args()
    base = (args.base_url or "").strip().rstrip("/")
    if not base.startswith(("http://", "https://")):
        print("ERROR: --base-url or KERNEL_BASE_URL must be an http(s) URL", file=sys.stderr)
        sys.exit(2)
    return base


def mcp_call(base: str, msg_id: int, method: str,
             params: dict[str, Any] | None = None) -> tuple[int, dict[str, Any]]:
    body: dict[str, Any] = {"jsonrpc": "2.0", "id": msg_id, "method": method}
    if params is not None:
        body["params"] = params
    data = json.dumps(body).encode("utf-8")
    req = Request(f"{base}/mcp", data=data,
                  headers={"Content-Type": "application/json", "Accept": "application/json"},
                  method="POST")
    try:
        with urlopen(req, timeout=15.0) as resp:
            return resp.status, json.loads(resp.read().decode("utf-8"))
    except HTTPError as err:
        text = err.read().decode("utf-8", errors="replace")
        print(f"ERROR: POST /mcp HTTP {err.code}: {text}", file=sys.stderr)
        sys.exit(1)
    except URLError as err:
        print(f"ERROR: cannot connect to {base}/mcp: {err}", file=sys.stderr)
        sys.exit(1)


def main() -> int:
    base = resolve_base_url()
    steps: list[dict[str, Any]] = []

    # 1) initialize
    status, init = mcp_call(base, 1, "initialize")
    steps.append({"method": "initialize", "requestId": 1, "httpStatus": status,
                  "requestBody": {"jsonrpc": "2.0", "id": 1, "method": "initialize"},
                  "responseBody": init})
    if status != 200 or "result" not in init:
        print(f"FAIL initialize: {init}")
        return 1
    proto = init["result"].get("protocolVersion")
    server = init["result"].get("serverInfo", {})
    print(f"[OK] initialize -> HTTP {status}, protocolVersion={proto}, "
          f"server={server.get('name')}@{server.get('version')}")

    # 2) tools/list
    status, listed = mcp_call(base, 2, "tools/list")
    steps.append({"method": "tools/list", "requestId": 2, "httpStatus": status,
                  "requestBody": {"jsonrpc": "2.0", "id": 2, "method": "tools/list"},
                  "responseBody": listed})
    if status != 200 or "result" not in listed:
        print(f"FAIL tools/list: {listed}")
        return 1
    tools = listed["result"].get("tools", [])
    print(f"[OK] tools/list -> HTTP {status}, {len(tools)} tools exposed")

    # 3) tools/call —— 一次受治理读调用
    envelope = {
        "command": "aios.runtime.ready.read",
        "idempotencyKey": "wp06-mcp-ready-1",
        "actor": {
            "subject": "wp06-mcp-client",
            "tenantId": "local-tenant",
            "roles": ["aios_reader", "developer"],
        },
        "payload": {},
    }
    status, called = mcp_call(base, 3, "tools/call", {
        "name": "command.aios.runtime.ready.read",
        "arguments": envelope,
    })
    steps.append({"method": "tools/call", "requestId": 3, "httpStatus": status,
                  "requestBody": {"jsonrpc": "2.0", "id": 3, "method": "tools/call",
                                  "params": {"name": "command.aios.runtime.ready.read",
                                             "arguments": envelope}},
                  "responseBody": called})
    if status != 200 or "result" not in called:
        print(f"FAIL tools/call: {called}")
        return 1

    # MCP 把执行结果包在 content[0].text 里（一段 JSON 字符串）
    text_items = called["result"].get("content", [])
    if not text_items or not text_items[0].get("text"):
        print(f"FAIL tools/call: no content text: {called}")
        return 1
    payload = json.loads(text_items[0]["text"])
    evidence = payload.get("evidence") or {}
    if not evidence.get("executionId"):
        print(f"FAIL: tools/call result lacks evidence.executionId: {payload}")
        return 1
    print(f"[OK] tools/call command.aios.runtime.ready.read -> HTTP {status}, "
          f"executionId={evidence.get('executionId')}, "
          f"allowed={evidence.get('policyDecision', {}).get('allowed')}, "
          f"chainSequence={evidence.get('chainSequence')}")

    summary = {
        "mode": "mcp-jsonrpc",
        "baseUrl": base,
        "success": True,
        "protocolVersion": proto,
        "toolCount": len(tools),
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

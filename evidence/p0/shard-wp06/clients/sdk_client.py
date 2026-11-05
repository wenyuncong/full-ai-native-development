"""WP0-6 外部客户端 ②：已发布 Python SDK 接入。

直接 import 仓库已发布的 sdk/python/kernel_client.py（KernelClient），
不修改 SDK 源码，仅通过 SDK 暴露的方法完成一次受治理调用：

  client.health()
  client.execute_command(envelope)

网关地址只通过命令行参数 --base-url 或环境变量 KERNEL_BASE_URL 注入。
SDK 目录通过本文件相对仓库根定位（不硬编码绝对路径、不硬编码端口）。

退出码：0 = 成功且返回真实 evidence；1 = 失败。
"""

from __future__ import annotations

import argparse
import json
import os
import sys
from pathlib import Path

# 定位仓库根：本文件位于 <repo>/evidence/p0/shard-wp06/clients/，
# 向上 4 层即仓库根。SDK 随仓库发布，无需 pip 安装。
REPO_ROOT = Path(__file__).resolve().parents[4]
SDK_PYTHON_DIR = REPO_ROOT / "sdk" / "python"
if not (SDK_PYTHON_DIR / "kernel_client.py").is_file():
    print(f"ERROR: published SDK not found at {SDK_PYTHON_DIR}", file=sys.stderr)
    sys.exit(2)
sys.path.insert(0, str(SDK_PYTHON_DIR))

from kernel_client import KernelClient, KernelApiError  # noqa: E402


def resolve_base_url() -> str:
    parser = argparse.ArgumentParser(description="WP0-6 published Python SDK client")
    parser.add_argument("--base-url", default=os.environ.get("KERNEL_BASE_URL", ""),
                        help="Gateway base URL. Defaults to KERNEL_BASE_URL env.")
    args = parser.parse_args()
    base = (args.base_url or "").strip().rstrip("/")
    if not base.startswith(("http://", "https://")):
        print("ERROR: --base-url or KERNEL_BASE_URL must be an http(s) URL", file=sys.stderr)
        sys.exit(2)
    return base


def main() -> int:
    base = resolve_base_url()
    # development 模式默认放行，无需 bearer token；SDK 仍支持可选 token。
    client = KernelClient(base_url=base, timeout_seconds=15,
                          bearer_token=os.environ.get("KERNEL_BEARER_TOKEN", ""))

    trace: list[dict[str, object]] = []

    # 1) health
    try:
        health = client.health()
        trace.append({"call": "health()", "ok": True, "response": health})
        print(f"[OK] client.health() -> {health}")
    except KernelApiError as err:
        print(f"FAIL client.health(): {err}", file=sys.stderr)
        return 1

    # 2) 受治理读调用
    envelope = {
        "command": "aios.runtime.ready.read",
        "idempotencyKey": "wp06-sdk-python-ready-1",
        "actor": {
            "subject": "wp06-sdk-python-client",
            "tenantId": "local-tenant",
            "roles": ["aios_reader", "developer"],
        },
        "payload": {},
    }
    try:
        out = client.execute_command(envelope)
    except KernelApiError as err:
        print(f"FAIL client.execute_command(): {err}", file=sys.stderr)
        return 1

    evidence = out.get("evidence") or {}
    trace.append({"call": "execute_command(envelope)", "ok": True, "response": out})
    if not evidence.get("executionId"):
        print(f"FAIL: response lacks evidence.executionId: {out}")
        return 1
    print(f"[OK] client.execute_command(\"{envelope['command']}\") -> "
          f"executionId={evidence.get('executionId')}, "
          f"allowed={evidence.get('policyDecision', {}).get('allowed')}, "
          f"chainSequence={evidence.get('chainSequence')}")

    summary = {
        "mode": "python-sdk",
        "baseUrl": base,
        "sdkPath": str(SDK_PYTHON_DIR / "kernel_client.py"),
        "success": True,
        "command": envelope["command"],
        "httpStatus": 200,
        "evidenceSummary": {
            "executionId": evidence.get("executionId"),
            "requestHash": evidence.get("requestHash"),
            "resultHash": evidence.get("resultHash"),
            "chainSequence": evidence.get("chainSequence"),
            "allowed": evidence.get("policyDecision", {}).get("allowed"),
            "targetReference": evidence.get("targetReference"),
        },
        "trace": trace,
    }
    print("---WP06-SUMMARY-JSON---")
    print(json.dumps(summary, ensure_ascii=False, indent=2))
    return 0


if __name__ == "__main__":
    sys.exit(main())

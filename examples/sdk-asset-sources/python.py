from sdk.python.kernel_client import KernelClient
import json
import os

client = KernelClient(os.environ.get("AI_KERNEL_URL", "http://127.0.0.1:8088"))
task_id = os.environ.get("AI_KERNEL_TASK_ID", "")
if task_id:
    print(json.dumps(client.task_context({"taskId": task_id}), ensure_ascii=False, indent=2))
    raise SystemExit(0)
result = client.asset_sources()
print(json.dumps([
    {
        "id": source["id"],
        "available": source["available"],
        "commit": source.get("fingerprint", {}).get("commit", ""),
        "skills": len(source.get("skills", [])),
    }
    for source in result["sources"]
], ensure_ascii=False, indent=2))

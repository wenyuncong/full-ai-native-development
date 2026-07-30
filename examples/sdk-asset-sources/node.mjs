import { KernelClient } from "../../sdk/node/kernel-client.mjs"

const client = new KernelClient(process.env.AI_KERNEL_URL || "http://127.0.0.1:8088")
const taskId = process.env.AI_KERNEL_TASK_ID || ""
if (taskId) {
  const context = await client.taskContext({ taskId })
  console.log(JSON.stringify(context, null, 2))
  process.exit(0)
}
const result = await client.assetSources()
console.log(JSON.stringify(result.sources.map((source) => ({
  id: source.id,
  available: source.available,
  commit: source.fingerprint?.commit || "",
  skills: source.skills?.length || 0
})), null, 2))

# AI-OS Governed Bridge

This example connects the Kernel to the AI-OS Python runtime without moving
agent, model, training, gene, or digital-life truth into Go.

The initial command catalog is deliberately narrow:

- `aios.runtime.ready.read`
- `aios.chat-capabilities.read`
- `aios.agent.run.safe`
- `agent-adapter.json`

`aios.agent.run.safe` only accepts `runtime.summary`,
`chat.capabilities.read`, and `task.plan`. It cannot run raw tools, mutate
files, train models, install packages, or proxy arbitrary user prompts.

`agent-adapter.json` is the AI-OS reference declaration for the neutral Agent
Adapter contract. It records task-context, capability-discovery,
orchestration, and evidence interfaces without moving AI-OS reasoning,
planning, cognition, or learning into the Kernel.

## Start

Set the same non-empty bridge token for the AI-OS engine and Kernel gateway:

```powershell
$env:AIOS_KERNEL_BRIDGE_TOKEN = "replace-with-a-local-secret"
pwsh G:\全ai开发通用架构\ai-development-kernel\scripts\ps1\start-kernel-gateway.ps1 `
  -AIOSBaseUrl "http://127.0.0.1:8000" `
  -AIOSBridgeToken $env:AIOS_KERNEL_BRIDGE_TOKEN `
  -HostManifest .\examples\ai-os\host-manifest.json `
  -NoBrowser
```

The AI-OS engine must receive the same `AIOS_KERNEL_BRIDGE_TOKEN` before it
starts. Kernel preserves the AI-OS operation ID and AI-OS evidence reference
inside its own immutable audit record.

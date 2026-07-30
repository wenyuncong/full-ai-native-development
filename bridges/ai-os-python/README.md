# AI-OS Python Bridge

This bridge invokes AI-OS runtime actions through its existing Python-owned APIs.

The bridge should return the AI-OS operation identifier, model trace, and durable evidence references. It must not reimplement agent routing, cognition, model selection, training, distillation, or self-learning behavior in the Kernel.

Connected capabilities:

```text
aios.runtime.ready.read
aios.chat-capabilities.read
aios.agent.run.safe
```

`aios.agent.run.safe` is not a raw chat proxy. Its initial allowlist is
`runtime.summary`, `chat.capabilities.read`, and `task.plan`; AI-OS rejects
file mutation, raw tools, training, package installation, and arbitrary agent
prompts. The Kernel forwards actor, tenant, trace, and idempotency metadata in
headers, and stores the AI-OS operation and evidence reference inside the
Kernel audit record.

The bridge token is supplied only through `AI_KERNEL_AIOS_BRIDGE_TOKEN` in the
Kernel process and `AIOS_KERNEL_BRIDGE_TOKEN` in the AI-OS process. It is never
accepted in a command payload or written to audit evidence.

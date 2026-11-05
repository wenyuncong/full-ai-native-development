# Third-Party Agent Reference Adapter

This example is runtime-neutral. It can describe a Codex, Claude, GPT, local,
or future Agent integration without copying its reasoning, planning, model, or
learning behavior into the Kernel.

The Agent reads one bounded task context, discovers declared Host capabilities,
submits only governed commands or declared workflows, and observes Kernel audit
evidence. Domain authorization, confirmation, idempotency, and verification
remain project and Kernel responsibilities.

```powershell
& "C:\Program Files\Go\bin\go.exe" run ./cmd/kernel validate-agent-adapter `
  .\examples\third-party-agent\agent-adapter.json
```

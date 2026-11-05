# AI Development Kernel Node SDK

Dependency-free ESM HTTP client for the public Kernel API.

```javascript
import { KernelClient } from "@ai-development-kernel/sdk"

const client = new KernelClient("http://127.0.0.1:8088")
console.log(await client.health())
```

The SDK does not embed domain rules, Agent runtime logic, credentials, or
fixed project paths.

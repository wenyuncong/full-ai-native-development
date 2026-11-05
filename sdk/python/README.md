# AI Development Kernel Python SDK

Dependency-free standard-library HTTP client for the public Kernel API.

```python
from kernel_client import KernelClient

client = KernelClient("http://127.0.0.1:8088")
print(client.health())
```

The SDK does not embed domain rules, Agent runtime logic, credentials, or
fixed project paths.

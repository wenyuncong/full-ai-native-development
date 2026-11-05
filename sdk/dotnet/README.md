# AI Development Kernel .NET SDK

Dependency-free .NET 8 HTTP client for the public Kernel API.

```csharp
using AiDevelopmentKernel.Sdk;

var client = new KernelClient("http://127.0.0.1:8088");
using var health = await client.HealthAsync();
```

The NuGet package identity is `AiDevelopmentKernel.Sdk` version `0.3.0`.
The SDK does not embed domain rules, Agent runtime logic, credentials, or fixed
project paths.

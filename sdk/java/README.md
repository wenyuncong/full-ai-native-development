# AI Development Kernel Java SDK

Dependency-free Java 17 HTTP client for the public Kernel API.

```java
KernelClient client = new KernelClient("http://127.0.0.1:8088");
System.out.println(client.health());
```

The Maven coordinate is `dev.aidevelopmentkernel:ai-development-kernel-sdk:0.3.0`.
The SDK does not embed domain rules, Agent runtime logic, credentials, or fixed
project paths.

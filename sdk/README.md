# SDKs

All SDKs call the same public HTTP contract. They do not embed domain rules,
Bridge credentials, fixed project paths, or business state.

| Language | Location | Runtime verification |
| --- | --- | --- |
| Go | `sdk/go` | Go tests |
| Java | `sdk/java/KernelClient.java` | Java syntax compile where JDK is available |
| Python | `sdk/python/kernel_client.py` | Standard-library source |
| Node | `sdk/node/kernel-client.mjs` | Node module syntax |
| .NET | `sdk/dotnet/KernelClient.cs` | Standard HttpClient source |

All clients expose health, Host directory, audit-chain status, direct command
execution, and workflow execution.

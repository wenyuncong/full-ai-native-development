# Go SDK

The Go SDK calls the public AI Development Kernel HTTP API. It does not embed
adapters, domain rules, credentials, or external-project paths.

```go
client, err := sdk.New("http://127.0.0.1:8088")
if err != nil {
    return err
}

result, err := client.ExecuteCommand(ctx, sdk.CommandRequest{
    Command:        "demo.echo",
    IdempotencyKey: "client-example-0001",
    Actor: sdk.Actor{
        Subject:  "developer@example.com",
        TenantID: "demo",
        Roles:    []string{"developer"},
    },
    Payload: map[string]any{"message": "hello kernel"},
})
```

Use `Hosts` or `Governance` before submitting work when an adopter requires
Host declaration visibility. Non-success API responses return `*sdk.APIError`
with the Kernel error code, HTTP status, and retryability.

# GERP Java Bridge

This bridge is an adapter boundary, not a replacement for GERP services.

## First connected capability

`gerp.access-profile.read` calls the existing GERP endpoint:

```text
GET /api/v1/access-profile/current
```

GERP already owns this read-only aggregate. It returns the authenticated operator's tenant, user, entitlements, capability decisions, and a stable `profileVersion`. The bridge returns only the identity scope and `profileVersion`; its evidence reference is:

```text
gerp://access-profile/{profileVersion}
```

## Delegated identity is mandatory

`AccessProfileTarget` receives an `AuthorizationProvider` from the host process. The provider must return a bearer credential that GERP recognizes for the current caller.

The bridge does not:

- store a reusable GERP service token;
- accept credentials in command payloads;
- infer a GERP login from `Envelope.Actor`;
- promote Kernel roles into GERP permissions.

GERP's authenticated principal remains the authority. The bridge transmits trace and idempotency metadata only as diagnostics; they do not replace GERP authorization.

## Host wiring

```go
target, err := gerpjava.NewAccessProfileTarget(gerpjava.AccessProfileTargetConfig{
  BaseURL: "https://gerp.internal.example",
  AuthorizationProvider: delegatedAuthorizationProvider,
})
if err != nil {
  return err
}

targets["gerp.access-profile.read"] = target
```

The gateway policy must separately register `gerp.access-profile.read` and assign its required Kernel role. A production integration should also establish token exchange or user-delegation trust with GERP before exposing this command.

## Next GERP capabilities

1. A read-only document query.
2. A read-only workflow/status query.
3. One explicitly confirmed low-risk action.

Do not put inventory, capital, accounting, approval, or document-state logic in this repository. The bridge maps an already authorized Kernel envelope to the existing GERP command boundary and returns GERP-owned evidence.

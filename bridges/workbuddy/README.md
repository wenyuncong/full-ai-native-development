# WorkBuddy Enterprise Bridge (Tencent)

This bridge invokes the Tencent WorkBuddy Enterprise open platform (2026-09
release) as a built-in default Kernel adapter. The Kernel only governs
actions: it validates the envelope, forwards bearer-authenticated calls, and
records the upstream reference. It does not reason, route agents, or interpret
session semantics.

Connected capabilities:

```text
workbuddy.skills.read
workbuddy.session.submit
workbuddy.sessions.observe
```

Grounded contract facts (https://cloud.tencent.com/document/product/1831/140342):

- Base path: `/v2/enterprises/{enterpriseId}/managedagent`
- Auth: `Authorization: Bearer pt_<appKey>` (application identity) or
  `Authorization: Bearer <ck_keyID>.<secret>` (personal identity)
- Success envelope: `{"code":0,"data":<business>,"msg":"OK","requestId":"..."}`
- Errors: 401 missing/invalid/expired credential, 403 enterprise mismatch, 429 rate limit

Not grounded (未查到):

- The control-plane host domain for the Bearer open surface. The public docs
  state only the base path; `*.tencentcloudapi.com` serves the separate
  TC3-HMAC signed surface and is not interchangeable. `baseURL` must be
  filled from the deployment environment.
- The request body schema for `POST /agents/{agentId}/sessions` beyond the
  path `agentId` parameter; the adapter forwards an empty JSON body until a
  confirmed body contract is provided.
- A session cancel endpoint — absent from the OpenAPI catalog.

Credentials are supplied only through the process environment
`AI_KERNEL_WORKBUDDY_API_KEY` and `AI_KERNEL_WORKBUDDY_ENTERPRISE_ID`;
they are never written to config or audit evidence. Without credentials,
`RegisterTargets` returns an empty map plus a disabled reason, never a fatal
error.

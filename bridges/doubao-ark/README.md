# Doubao Ark Bridge (Volcano Ark)

This bridge invokes the Volcano Ark (Doubao) model service as a built-in
default Kernel adapter. The Kernel only governs actions: it validates the
payload envelope, forwards the request, and records the upstream reference. It
does not reason, select models, parse tool-call semantics, or implement
inference.

Connected capabilities:

```text
doubao.capabilities.read
doubao.chat.submit
```

- `doubao.capabilities.read` is a local manifest read. Volcano Ark does not
  publish a model-list REST endpoint, so the manifest declares supported
  protocols and documentation references instead of a remote discovery call.
- `doubao.chat.submit` forwards governed chat completions to
  `POST {baseURL}/chat/completions` with `Authorization: Bearer <ARK_API_KEY>`.

Grounded contract facts:

- Base URL: `https://ark.cn-beijing.volces.com/api/v3`
- Auth: `Authorization: Bearer $ARK_API_KEY` (https://console.volcengine.com/ark/region:cn-beijing/apikey)
- Docs: https://www.volcengine.com/docs/82379/1554677

Credentials are supplied only through the process environment
`AI_KERNEL_DOUBAO_ARK_API_KEY`; they are never written to config or audit
evidence. Without a key, `doubao.chat.submit` degrades to disabled and
`doubao.capabilities.read` remains available.

Not provided (未查到): async observe surface and cancel endpoint — Ark chat
completions are synchronous.

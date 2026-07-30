export class KernelApiError extends Error {
  constructor(status, body) {
    super(`Kernel API HTTP ${status}: ${body}`)
    this.status = status
    this.body = body
  }
}

export class KernelClient {
  constructor(baseUrl, { fetchImpl = globalThis.fetch, bearerToken = "" } = {}) {
    if (!/^https?:\/\//.test(baseUrl)) throw new TypeError("Kernel base URL must use HTTP or HTTPS")
    if (!fetchImpl) throw new TypeError("A fetch implementation is required")
    this.baseUrl = baseUrl.replace(/\/$/, "")
    this.fetch = fetchImpl
    this.bearerToken = bearerToken.trim()
  }

  health() { return this.#get("/healthz") }
  hosts() { return this.#get("/v1/hosts") }
  auditChain() { return this.#get("/v1/audit/chain") }
  assetSources() { return this.#get("/v1/assets/sources") }
  taskContext(payload) { return this.#post("/v1/tasks/context", payload) }
  executeCommand(payload) { return this.#post("/v1/commands/execute", payload) }
  executeWorkflow(payload) { return this.#post("/v1/workflows/execute", payload) }

  async #get(path) {
    return this.#send(path, { method: "GET" })
  }

  async #post(path, payload) {
    return this.#send(path, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload)
    })
  }

  async #send(path, options) {
    if (this.bearerToken) {
      options.headers = { ...(options.headers || {}), Authorization: `Bearer ${this.bearerToken}` }
    }
    const response = await this.fetch(`${this.baseUrl}${path}`, options)
    const body = await response.text()
    if (!response.ok) throw new KernelApiError(response.status, body)
    return JSON.parse(body)
  }
}

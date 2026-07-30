"""Dependency-free client for the public AI Development Kernel HTTP API."""

from __future__ import annotations

import json
from urllib.error import HTTPError
from urllib.request import Request, urlopen


class KernelApiError(RuntimeError):
    """A non-success Kernel API response."""


class KernelClient:
    def __init__(self, base_url: str, timeout_seconds: int = 15, bearer_token: str = "") -> None:
        if not base_url.startswith(("http://", "https://")):
            raise ValueError("Kernel base URL must use HTTP or HTTPS")
        self.base_url = base_url.rstrip("/")
        self.timeout_seconds = timeout_seconds
        self.bearer_token = bearer_token.strip()

    def health(self) -> dict:
        return self._get("/healthz")

    def hosts(self) -> dict:
        return self._get("/v1/hosts")

    def audit_chain(self) -> dict:
        return self._get("/v1/audit/chain")

    def asset_sources(self) -> dict:
        return self._get("/v1/assets/sources")

    def task_context(self, request: dict) -> dict:
        return self._post("/v1/tasks/context", request)

    def execute_command(self, request: dict) -> dict:
        return self._post("/v1/commands/execute", request)

    def execute_workflow(self, request: dict) -> dict:
        return self._post("/v1/workflows/execute", request)

    def _get(self, path: str) -> dict:
        return self._send(Request(self.base_url + path, headers=self._headers(), method="GET"))

    def _post(self, path: str, payload: dict) -> dict:
        request = Request(
            self.base_url + path,
            data=json.dumps(payload).encode("utf-8"),
            headers=self._headers({"Content-Type": "application/json"}),
            method="POST",
        )
        return self._send(request)

    def _send(self, request: Request) -> dict:
        try:
            with urlopen(request, timeout=self.timeout_seconds) as response:
                return json.loads(response.read().decode("utf-8"))
        except HTTPError as error:
            body = error.read().decode("utf-8")
            raise KernelApiError(f"Kernel API HTTP {error.code}: {body}") from error

    def _headers(self, values: dict | None = None) -> dict:
        result = dict(values or {})
        if self.bearer_token:
            result["Authorization"] = f"Bearer {self.bearer_token}"
        return result

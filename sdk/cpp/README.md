# Kernel C++ SDK

`KernelClient.hpp` is a C++17 wrapper over the dependency-free C SDK. Supply a
project-owned `kernel_http_post_fn` backed by the existing HTTPS/TLS client.

It does not contain domain rules, credentials, MCP tools, or an executor.

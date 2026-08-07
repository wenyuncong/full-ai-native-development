# Native C/C++ Host Example

This CMake C++17 template supports desktop, edge, hardware, and local executor
projects. The sample transport is deterministic; replace it with the existing
HTTPS/TLS client of the adopting project.

```powershell
cmake -S . -B build
cmake --build build
.\build\native_host
```

Before production use, declare only verified commands in `kernel-host.json`.
Writes still use the same Kernel policy, confirmation, idempotency, audit, and
evidence path as every other language.

This machine has no CMake or C/C++ compiler, so the template is source-reviewed
but not locally compiled here.

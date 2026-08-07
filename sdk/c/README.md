# Kernel C SDK

The C SDK does not bundle a TLS stack, HTTP library, JSON parser, or credential
store. An adopter supplies one HTTP POST callback from its current platform
client such as WinHTTP, libcurl, Qt, or an embedded SDK.

It exposes `kernel_execute_command` and `kernel_task_context`. The project
continues to own domain rules and response parsing.

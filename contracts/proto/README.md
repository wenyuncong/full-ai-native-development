# Protobuf / gRPC 契约

`kernel-v0.2.proto` 是内部高性能调用的语言无关契约源文件。HTTP/OpenAPI 仍是当前可运行网关的公共入口。

本仓库当前不提交生成代码，也没有把 HTTP 网关伪装成已部署的 gRPC 服务：本机没有 `protoc` 时仍可验证 JSON Schema、HTTP、MCP、CLI 和 SDK。接入方应在自己的发布链中使用受控版本的 `protoc` 和插件生成代码，并通过契约兼容性测试后再启用 gRPC 监听器。

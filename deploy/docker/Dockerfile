FROM golang:1.24-alpine AS build

WORKDIR /src
COPY go.mod ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/kernel-gateway ./cmd/kernel-gateway

FROM alpine:3.21

RUN addgroup -S kernel && adduser -S kernel -G kernel
WORKDIR /app
COPY --from=build /out/kernel-gateway /app/kernel-gateway
RUN mkdir -p /app/data && chown -R kernel:kernel /app

USER kernel
EXPOSE 8088
VOLUME ["/app/data"]
ENV AI_KERNEL_AUDIT_PATH=/app/data/audit.jsonl
ENV AI_KERNEL_AUDIT_ANCHOR_PATH=/app/data/audit-anchors.jsonl

# 认证模式需显式配置：
# - 开发模式：AI_KERNEL_AUTH_MODE=development（仅用于本地开发，生产环境禁用）
# - 静态令牌：AI_KERNEL_AUTH_MODE=static-bearer + AI_KERNEL_STATIC_BEARER_TOKEN=xxx
# - OIDC JWKS：AI_KERNEL_AUTH_MODE=oidc-jwks + AI_KERNEL_OIDC_JWKS_URL=xxx
# 未配置有效认证模式时程序启动失败（fail-closed）

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget --no-verbose --tries=1 --spider http://localhost:8088/healthz || exit 1

ENTRYPOINT ["/app/kernel-gateway"]

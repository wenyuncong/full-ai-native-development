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
ENV AI_KERNEL_AUTH_MODE=development

ENTRYPOINT ["/app/kernel-gateway"]

# باید با خط `go` در src/go.mod هم‌خوان باشد (فعلاً 1.26.5)
ARG GO_IMAGE=docker.arvancloud.ir/library/golang:1.26-bookworm
ARG RUNTIME_IMAGE=docker.arvancloud.ir/library/debian:bookworm-slim

FROM ${GO_IMAGE} AS builder
ENV GOTOOLCHAIN=auto
ENV GOPROXY=https://goproxy.io,direct
ENV GOSUMDB=off
WORKDIR /app
COPY src/go.mod src/go.sum ./
COPY src/pkg/go-plus ./pkg/go-plus
COPY src/ ./
RUN CGO_ENABLED=0 go build -o /monitoring-api .

FROM ${RUNTIME_IMAGE}
RUN apt-get update && apt-get install -y ca-certificates wget && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=builder /monitoring-api .
COPY scripts/clickhouse/init.sql /app/scripts/clickhouse/init.sql
COPY web /app/web
EXPOSE 8000 50051
CMD ["./monitoring-api"]

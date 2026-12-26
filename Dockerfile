# syntax=docker/dockerfile:1

ARG GO_IMAGE=golang:alpine
FROM --platform=$BUILDPLATFORM ${GO_IMAGE} AS builder

ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG VERSION=docker

WORKDIR /src
ENV GOTOOLCHAIN=auto

COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal
COPY LICENSE THIRD_PARTY_NOTICES ./

RUN mkdir -p /out && \
    CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
      go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" \
      -o /out/nju-connect ./cmd/nju-connect && \
    if [ -d ./cmd/nju-connect-desktop ]; then \
      CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
        go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" \
        -o /out/nju-connect-desktop ./cmd/nju-connect-desktop; \
    fi && \
    install -d -m 0700 /out/state

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -g 10001 -S nju && \
    adduser -u 10001 -S -G nju -h /var/lib/nju-connect -s /sbin/nologin nju

COPY --from=builder /out/nju-connect /usr/local/bin/nju-connect
COPY --from=builder /src/LICENSE /src/THIRD_PARTY_NOTICES /usr/share/doc/nju-connect/
COPY --from=builder --chown=10001:10001 /out/state /var/lib/nju-connect

# nju-connect requires NJU_CONNECT_CONFIG_DIR to be owned by the running UID (10001)
# with strict owner-only permissions (0700), and config/secret files to be 0600.
ENV NJU_CONNECT_CONFIG_DIR=/var/lib/nju-connect

USER 10001:10001
WORKDIR /var/lib/nju-connect

# nju-connect binds its SOCKS5 listener strictly to numeric loopback (default 127.0.0.1:1081).
# Use host network mode, container network sharing (network_mode: "service:nju-connect"),
# or the companion gateway forwarder in compose.yaml to expose SOCKS5 to other containers or LAN.
EXPOSE 1081/tcp

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
  CMD ["/usr/local/bin/nju-connect", "status"]

ENTRYPOINT ["/usr/local/bin/nju-connect"]
CMD ["connect"]

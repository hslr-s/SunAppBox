# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM node:22-bookworm-slim AS frontend
WORKDIR /src/web
RUN corepack enable
COPY web/package.json web/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm build

FROM --platform=$BUILDPLATFORM golang:1.22.10-bookworm AS backend
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
RUN CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" \
    go build -mod=readonly -trimpath -ldflags='-s -w' -o /out/sun-appbox ./cmd/sun-appbox

FROM alpine:3.22
RUN apk add --no-cache ca-certificates \
    && addgroup -S -g 10001 appbox \
    && adduser -S -D -H -u 10001 -G appbox appbox \
    && install -d -m 0700 -o appbox -g appbox /data
COPY --from=backend /out/sun-appbox /usr/local/bin/sun-appbox
COPY --from=frontend /src/web/dist /opt/sun-appbox/web
COPY LICENSE TRADEMARKS.md /opt/sun-appbox/
ENV APPBOX_ADDR=0.0.0.0:8300 APPBOX_WEB_DIR=/opt/sun-appbox/web APPBOX_DATA=/data GIN_MODE=release
EXPOSE 8300
VOLUME ["/data"]
USER 10001:10001
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
    CMD wget -q -T 2 -O /dev/null http://127.0.0.1:8300/api/health || exit 1
ENTRYPOINT ["/usr/local/bin/sun-appbox"]

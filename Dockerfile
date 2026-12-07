# syntax=docker/dockerfile:1

# Build on the runner's own platform and cross-compile, so arm64 images need no emulation.
# Generated code (sqlc, templ) and the CSS are committed, so only the Go toolchain is needed.
FROM --platform=$BUILDPLATFORM golang:1.27.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY cmd ./cmd
COPY internal ./internal
ARG TARGETOS TARGETARCH VERSION=dev
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/mwga ./cmd/mwga \
    && mkdir -p /out/data

# static: no libc and no shell, only CA certificates, tzdata and /etc/passwd.
# nonroot: runs as uid 65532, which owns /data.
FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/mwga /mwga
COPY --from=build --chown=65532:65532 /out/data /data
ENV MWGA_DB=/data/mwga.db \
    MWGA_ADDR=0.0.0.0:8080
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/mwga"]
CMD ["serve"]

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
# timetzdata embeds the time zone database, so TZ works without OS files.
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -tags timetzdata -ldflags="-s -w -X main.version=${VERSION}" -o /out/mwga ./cmd/mwga \
    && mkdir -p /out/data /out/tmp

# scratch: the smallest distroless image, nothing but the binary. No CA certificates
# are needed (mwga only serves, it never calls out over TLS), and no gcr.io pull,
# which fails over IPv6 on the release runner.
FROM scratch
COPY --from=build /out/mwga /mwga
COPY --from=build --chown=1000:1000 /out/data /data
# import-actual unpacks the export into a temp directory, and scratch has no /tmp.
COPY --from=build --chown=1000:1000 /out/tmp /tmp
USER 1000:1000
ENV MWGA_DB=/data/mwga.db \
    MWGA_ADDR=0.0.0.0:8080
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/mwga"]
CMD ["serve"]

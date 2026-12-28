# syntax=docker/dockerfile:1

# Builds on the host's platform and cross-compiles, which is much faster than
# emulating the target platform.
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS builder
WORKDIR /src

# dependencies first, so that they are only downloaded when they change
COPY go.mod go.sum ./
RUN go mod download

# a VERSION file is optional
COPY *.go VERSION* ./
COPY cmd ./cmd
COPY internal ./internal
COPY mcpserver ./mcpserver
COPY standalone ./standalone
COPY storage ./storage

# a static binary, as the final image has nothing else in it
ARG TARGETOS TARGETARCH
# what "grpcui -version" says; by default what is in the VERSION file, if any
ARG VERSION
RUN version="${VERSION:-$(cat VERSION 2>/dev/null || echo 'dev build')}" && \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X \"main.version=$version\"" -o /out/grpcui ./cmd/grpcui
RUN mkdir /out/data

FROM scratch
LABEL org.opencontainers.image.title="grpcui" \
      org.opencontainers.image.description="A web UI for gRPC servers" \
      org.opencontainers.image.source="https://github.com/jakin010/grpcui" \
      org.opencontainers.image.licenses="MIT"
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /out/grpcui /bin/grpcui
# for a database, with -db /data/grpcui.db and a volume; writable for all, so
# that it also works with another user
COPY --from=builder --chown=65532:65532 --chmod=1777 /out/data /data

# not root
USER 65532:65532
EXPOSE 8080

# whether the web UI answers, not whether the gRPC server is up
HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --start-interval=1s \
    CMD ["/bin/grpcui", "-healthcheck"]

ENTRYPOINT ["/bin/grpcui", "-bind=0.0.0.0", "-port=8080", "-open-browser=false"]

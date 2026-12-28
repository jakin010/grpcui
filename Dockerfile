# syntax=docker/dockerfile:1

# Builds on the host's platform and cross-compiles, which is much faster than
# emulating the target platform.
FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS builder
WORKDIR /src

# dependencies first, so that they are only downloaded when they change
COPY go.mod go.sum ./
RUN go mod download

# VERSION is optional: "make docker" and the release script write it
COPY *.go VERSION* ./
COPY cmd ./cmd
COPY internal ./internal
COPY mcpserver ./mcpserver
COPY standalone ./standalone
COPY storage ./storage

# a static binary, as the final image has nothing else in it
ARG TARGETOS TARGETARCH
RUN version="$(cat VERSION 2>/dev/null || echo 'dev build')" && \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X \"main.version=$version\"" -o /out/grpcui ./cmd/grpcui
RUN mkdir /out/data

FROM scratch
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=builder /out/grpcui /bin/grpcui
# for a database, with -db /data/grpcui.db and a volume
COPY --from=builder --chown=65532:65532 --chmod=700 /out/data /data

# not root
USER 65532:65532
EXPOSE 8080

ENTRYPOINT ["/bin/grpcui", "-bind=0.0.0.0", "-port=8080", "-open-browser=false"]

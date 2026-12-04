# Build a static binary, then copy it onto a non-root distroless image.
# Distroless has no shell, so this image has no HEALTHCHECK instruction.
# Orchestrators should probe GET /healthz.
#
# The build stage runs on the builder's own platform and cross-compiles, so a
# multi-platform build (linux/amd64 and linux/arm64) needs no emulation.
FROM --platform=$BUILDPLATFORM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=0.1.0
ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -trimpath \
    -ldflags="-s -w -X github.com/eduardomedina230/zplstudio/internal/version.Version=${VERSION}" \
    -o /out/zplstudio ./cmd/zplstudio

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/zplstudio /zplstudio
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/zplstudio"]
LABEL org.opencontainers.image.source="https://github.com/eduardomedina230/zplstudio" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.title="zplstudio" \
      org.opencontainers.image.description="Self-hosted ZPL to PNG/PDF converter"

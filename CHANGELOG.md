# Changelog

## Unreleased

- ZPL copied from JSON or a log, on one line with literal `\n` sequences and optionally wrapped in quotes, is unescaped before parsing instead of rendering as garbage. A warning says it happened.

## 0.1.0 — 2026-12-04

First public release.

- Parse a ZPL subset and render it to a 1-bit PNG or a multi-page PDF, including text, boxes, circles, diagonals, Code 128, Code 39, EAN-13, QR, and `^GF` graphics (ASCII hex, run-length shorthand, and Z64).
- HTTP API (`/v1/render`, `/v1/lint`, `/healthz`, `/version`) and a static preview page.
- `zplstudio serve`, `render`, and `lint` in one binary.
- `^LR` reverses the fields that follow it, as on a printer, and `^FM` places a field at its first origin.
- Bounded memory for hostile input: numeric parameters are clamped to the ZPL limit of 32000, shapes are clipped to the label, and fields too large to draw are skipped with a warning. `ZPLSTUDIO_MAX_PIXELS` caps the summed label area of a request and `ZPLSTUDIO_MAX_CONCURRENCY` caps renders in flight.
- Multi-arch Docker image (amd64 and arm64) on distroless Debian 13, published to GHCR with an SBOM and provenance, plus binaries for Linux, macOS, and Windows.
- Built with Go 1.27. CI runs gofmt, vet, staticcheck, govulncheck, race tests, and parser and renderer fuzzing.

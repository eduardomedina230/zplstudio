# Changelog

## Unreleased

- Fix: a box, circle, diagonal, text, or barcode with a huge declared size could make the process allocate gigabytes and be killed. Numeric parameters are now clamped to 32000, shapes are clipped to the label, and oversized fields are skipped with a warning.
- `ZPLSTUDIO_MAX_PIXELS` caps the summed label area of a render request, and `ZPLSTUDIO_MAX_CONCURRENCY` caps renders in flight (503 `busy` with `Retry-After` when none frees up in time).
- Build with Go 1.27 and current dependencies; the image is now multi-arch (amd64 and arm64), based on distroless Debian 13, and published with an SBOM and provenance.
- CI runs gofmt, staticcheck, govulncheck, and a short parser fuzz; actions are pinned by commit and kept current by Dependabot.
- A missing static asset returns `"not found"` instead of `"bad input"`.

## 0.1.0 — 2026-12-04

First public release.

- Parse a ZPL subset and render it to a 1-bit PNG or a multi-page PDF, including text, boxes, circles, diagonals, Code 128, Code 39, EAN-13, QR, and `^GF` graphics (ASCII hex, run-length shorthand, and Z64).
- HTTP API (`/v1/render`, `/v1/lint`, `/healthz`, `/version`) and a static preview page.
- `zplstudio serve`, `render`, and `lint` in one binary.
- Docker image, Compose file, and GitHub Actions for tests and tagged releases.

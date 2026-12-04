# Changelog

## 0.1.0 — 2026-12-04

First public release.

- Parse a ZPL subset and render it to a 1-bit PNG or a multi-page PDF, including text, boxes, circles, diagonals, Code 128, Code 39, EAN-13, QR, and `^GF` graphics (ASCII hex, run-length shorthand, and Z64).
- HTTP API (`/v1/render`, `/v1/lint`, `/healthz`, `/version`) and a static preview page.
- `zplstudio serve`, `render`, and `lint` in one binary.
- Docker image, Compose file, and GitHub Actions for tests and tagged releases.

# Changelog

## Unreleased

- Font 0 and `^A@` draw with ZPL Studio Condensed, a bold condensed face built from Barlow Condensed Bold (OFL). Fonts A–H use their fixed cell sizes.
- Font 0 is sized like a Zebra's: capitals fill 72% of the cell height and start at the `^FO` origin, in every rotation. Text used to come out about a fifth smaller and sit a few dots low. Small text is binarized at 50% gray, so it no longer looks smudged. Advance widths are fitted per character class to a reference render, so lines come within about 4% of a Zebra's width and the hyphen prints as a spaced dash.
- `^SN`, `^SF`, and `^PQ`: a label with serialized fields is drawn once per `^PQ` copy (up to 50), with counters and barcode data advancing on each, so a "001/002" package label also shows its "002/002" copy.
- Linear barcodes start at the field origin with no quiet zone, as on a printer. They used to sit 10 modules to the right (or below, when rotated) and paint white over whatever was beside them; bar spaces now print nothing.
- Code 128 is encoded the way a Zebra does it. In `^BC` mode `N`, the default, the symbol stays in subset B unless the data has invocation codes (`>;`, `>5`, `>8`, …), which are now honored and left out of the interpretation line. Mode `A` optimizes, and mode `D` draws GS1-128. Both barcodes of a real shipping label now match a reference render dot for dot. Numeric data in mode `N` comes out wider than before, as it does on a printer.
- Printer settings `^PR`, `^MD`, `~SD`, `^MM`, `^MN`, `^MT`, and `^JU` are accepted without a warning.
- An empty parameter, as in `^FO,50` or `^BQ,2,10`, keeps its place, so the parameters after it are no longer read one slot early. An invalid barcode orientation such as `^BCE` warns and no longer drops the height that follows it.
- QR field data loses its first three characters, as on a printer: they are the `QA,`-style header even when they are not a valid one, so data such as `pqtMTY01…` encodes `MTY01…`. Without a valid level in the header, `^BQ`'s level or `Q` applies (it was `M`). QR codes sit on the field origin with no quiet zone, so a magnified QR no longer runs into its neighbors.
- Fixed-pitch fonts A–H center each glyph in its cell, so narrow letters such as I no longer leave gaps (`CI RCUI TO` reads `CIRCUITO`).
- Concurrent renders no longer wait on one another to draw text: font faces are pooled per size instead of built under a global lock. On an 8-core machine a real 3-page shipping label goes from about 35 to 90 renders a second, and the output is unchanged. Square boxes fill a row at a time. `make bench` renders the examples alone and in parallel.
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

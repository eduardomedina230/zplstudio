# Architecture

zplstudio is one Go binary. `cmd/zplstudio` calls `internal/cli`. `serve` starts `internal/server`. `render` and `lint` call the parser and, for render, `internal/render` directly.

```
ZPL text
  → internal/parser   lexer and stateful parser
  → []model.Label     elements already positioned with ^LH applied
  → internal/render   image.Paletted, then PNG or PDF
```

## Parser

The lexer splits on the current caret (default `^`) and tilde (default `~`). `^CC` / `~CC` change the caret and `^CT` / `~CT` change the tilde, each to a single byte. Command names are two characters, except `^A`, which includes the font id (`^A0`, `^A@`). Arguments run until the next prefix. `^FX` consumes a comment.

The parser keeps printer state across labels and field state inside a label. Field data is decoded with `^FH` first (bytes), then with `^CI`: UTF-8 for 28, ISO-8859-1 otherwise. `^GF` data is expanded before it becomes a `model.Element`.

Malformed input returns warnings. The parser does not panic.

## Renderer

Dots are pixels. Density maps to nominal DPI: 6 → 152, 8 → 203, 12 → 300, 24 → 600. A request size in inches wins over `^PW` / `^LL`. The canvas is a 1-bit palette (white, black). Sprites use a third index that means "leave the pixel alone", which is how `^FR` can XOR only the ink.

Text uses the embedded ZPL Studio Condensed face (derived from Barlow Condensed Bold; see `tools/fontgen`) parsed once and drawn with no hinting, so the PNG does not depend on the host. Font 0 and `^A@` are proportional. Fonts A–H are monospaced cells. Barcodes come from `github.com/boombuler/barcode`. PDF pages come from `github.com/go-pdf/fpdf`: one custom page per label, margins zero, the PNG registered at the label size. The PDF creation date is fixed so two runs do not differ by a timestamp. PNG bytes are the golden-test target; PDF bytes are not.

Drawing stops when the request context is canceled. Sides are capped at 12000 pixels and the canvas at 40 million pixels. Numeric command parameters are clamped to the ZPL maximum of 32000 with a warning. Boxes, circles, and diagonals are drawn straight onto the canvas and only over the pixels that land on it, so a huge declared size costs no more than the label. Text, barcodes, and graphics use scratch sprites under the same size cap; a field that would need a larger one is skipped with a warning instead of allocating it.

## HTTP

`internal/server` wraps the mux with a request id, panic recovery, JSON logging, nosniff and referrer headers, optional CORS, and a timeout context. The preview files in `web/` are embedded with `go:embed` and served as `/`, `/app.js`, and `/style.css`. The page debounces edits by 400 ms and asks for a PNG and, separately, `?warnings=json`.

Nothing in the render path dials the network.

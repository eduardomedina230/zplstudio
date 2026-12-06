# Supported ZPL commands

Status values:

- **supported** — the parameters that affect v0.1 output are applied.
- **partial** — the command works, with the limits in the notes. Do not assume a missing parameter matches a printer.
- **planned** — recognized as future work. Unknown commands are not planned; they produce a warning and parsing continues.

Unknown commands never abort the label. A warning is `{command, position, message}`.

Parameters are positional, as on a printer: an empty one (`^FO,50`, `^BQ,2,10`) keeps its default and the ones after it stay in place.

## Label structure

| Command | Status | Notes |
| --- | --- | --- |
| `^XA` `^XZ` | supported | Each pair is one label. An unclosed `^XA` is closed with a warning. `^XZ` outside a label warns and is ignored. |
| `^PW` | supported | Print width in dots. Non-positive values warn and keep the previous width. |
| `^LL` | supported | Label length in dots. Same rule as `^PW`. |
| `^LH` | supported | Label home. Added to later field origins. |
| `^LR` | supported | `Y` or an empty parameter acts like `^FR` on the current field and every later one, until `^LRN`. Fields drawn before it are not inverted, so text followed by `^LRY` and a filled `^GB` comes out white on black. |
| `^FX` | supported | Comment. Ignored. |
| `^PR` `^MD` `~SD` `^MM` `^MN` `^MT` `^JU` | supported | Printer settings (speed, darkness, media handling, saving the configuration). They do not change which dots print, so they are accepted without a warning and ignored. |
| `^CI` | partial | `28` selects UTF-8, so á, é, and ñ in the source render as themselves. Any other value is treated as ISO-8859-1. Named code pages are planned. |
| `^CC` `~CC` `^CT` `~CT` | supported | Change the caret or tilde prefix to one byte. The new character is stored and later commands use it. A missing character warns. |

Printer state (`^PW`, `^LL`, `^LH`, `^CF`, `^BY`, `^FW`, `^CI`, `^LR`) carries from one label to the next. Field origin, font override, `^FR`, `^FB`, and `^FH` reset when a label opens and when a field closes.

## Fields and text

| Command | Status | Notes |
| --- | --- | --- |
| `^FO` | supported | Field origin `x,y`. A third alignment parameter is parsed and not applied. |
| `^FM` | partial | Multiple field origin. The first `x,y` pair is used like `^FO` for any field; further pairs (meant for PDF417 symbols that span several places) warn and are ignored. |
| `^FT` | supported | For text and barcodes, the point is the baseline-left or the bottom row, then rotation is applied around it. For boxes, circles, diagonals, and graphics, `y` is the bottom row of an unrotated element. |
| `^FD` `^FS` | supported | Field data runs until `^FS`. Only a trailing CR or LF is trimmed. A second `^FD` in the same field warns and replaces the data. |
| `^FH` | supported | Hex escapes. The default indicator is `_`, so `_C3_A9` is UTF-8 é when `^CI28` is active. The indicator can be changed. |
| `^FR` | supported | Reverse print. The dots the field prints are XOR-ed onto the label; its white pixels (bar spaces, 0 bits of `^GF`) leave the label unchanged. |
| `^FB` | supported | Block `width,maxLines,lineSpacing,justification,hangingIndent`. Justification is `L`, `C`, `R`, `J` (and `0`, `1`, `2`). `\&` and newlines break lines. A non-positive width warns and is ignored. |
| `^FW` | partial | Default field orientation `N`, `R`, `I`, or `B`. The justification parameter is parsed and is not used as a layout default. |
| `^CF` | partial | Default font id, height, and width. `0` and `@` use the proportional face. `A`–`H` use the monospaced cells below. Any other id is drawn with font 0 metrics and a warning. |
| `^A` | partial | `^A0` and `^A@` set height, width, and orientation `N/R/I/B`. The height is the cell: capitals fill 72% of it and their tops sit on the `^FO` origin, as on a Zebra; accents and parentheses can rise a little above it. Advances come from ZPL Studio Condensed (Barlow Condensed Bold, OFL, with per-character widths from `tools/fontgen/widths.csv`). The shapes match that source face, not Zebra's CG Triumvirate. A different width scales every advance by width/height. `^A@` accepts a printer font name and does not load that file. `^AA`–`^AH` snap to an integer multiple of the base cell: A 9×5, B 11×7, C 18×10, D 18×10, E 28×15, F 26×13, G 60×40, H 21×13. A size below the base cell stays at one multiple. Each glyph is centered in its cell. |

Rotation `N` is upright, `R` is 90° clockwise, `I` is 180°, `B` is 270° clockwise. For `^FO`, the origin is the top-left of the axis-aligned box after rotation.

## Boxes and lines

| Command | Status | Notes |
| --- | --- | --- |
| `^GB` | supported | Width, height, thickness, color `B` or `W`, rounding 0–8. Thickness at least the width or height fills the box. |
| `^GC` | supported | Circle diameter, thickness, and color. |
| `^GD` | supported | Diagonal width, height, thickness, color, and direction `R` (`/`) or `L` (`\`). |

`^GB`, `^GC`, `^GD`, and `^GF` do not follow `^FW` rotation.

## Barcodes

`^BY` sets the module width, the wide/narrow ratio, and the default bar height used by later barcodes.

As on a printer, a linear barcode's first bar sits on the field origin and no quiet zone is added: leave that room in the layout. Bar spaces print nothing, so whatever is under the symbol shows through them.

| Command | Status | Notes |
| --- | --- | --- |
| `^BY` | partial | Module width and bar height are used. The ratio is stored. The Code 39 encoder keeps its own ratio. |
| `^BC` | partial | Code 128. Orientation, height, interpretation line (`Y`/`N`, above or below), and mode are used. Mode `N` (the default) works like a printer: subset B unless the data has invocation codes — `>9` `>:` `>;` start in A, B, or C; `>5` `>6` `>7` switch to C, B, or A (`>6` is FNC4 in B, `>7` in A); `>8` is FNC1; `>0` is `>`; `>=` is `~`; `>1`–`>4` are DEL, FNC3, FNC2, and SHIFT. A lone digit or a letter in subset C switches to B. Invocation codes are left out of the interpretation line. Mode `A` picks subsets itself (C for runs of 4+ digits at an end, 6+ in the middle). Mode `D` is GS1-128: a leading FNC1, parentheses and spaces left out of the bars and kept in the interpretation line. Mode `U` is drawn as `A` with a warning. The UCC check-digit flag is parsed; `Y` warns and the extra digit is not applied. An unknown orientation letter warns and keeps the later parameters in place. |
| `^B3` | partial | Code 39. Orientation, check digit, height, and interpretation line are used. Full ASCII is selected only when the data needs it. |
| `^BE` | partial | EAN-13. Orientation, height, and interpretation line are used. |
| `^BQ` | partial | QR model 2. Magnification, or `^BY` module width when magnification is omitted. As on a printer, the first three characters of the field data are a header — error correction, input mode, and a comma, as in `QA,` — and are never encoded, even when they are not a valid header (some senders put three throwaway letters there; a warning says so). The level comes from the header when it is `H`, `Q`, `M`, or `L`, else from `^BQ`'s fourth parameter, else `Q`. Manual input mode (`QM,`) skips the `N`, `A`, or `Bnnnn` mode prefix and otherwise draws as automatic. The symbol's corner sits on the field origin with no quiet zone, and light modules print nothing. Other models warn and are drawn as model 2. Mask is ignored. |

## Serialization and copies

| Command | Status | Notes |
| --- | --- | --- |
| `^SN` | partial | `^SNv,n,z` replaces `^FD`. The digits at the end of `v` count by `n` (negative counts down) on each copy. `z=Y` keeps the number's width with leading zeros; otherwise the later numbers are printed without padding. |
| `^SF` | partial | `^SFa,b` after `^FD`. Mask `a` and increment `b` line up with the right end of the data. Mask characters: `D` decimal, `H` hex, `O` octal, `A` letters, `N` digits then letters, `%` skipped; lowercase writes lowercase. A carry past the leftmost masked position is dropped, so the field wraps. |
| `^PQ` | partial | `^PQq,p,r,o`. When a label has `^SN` or `^SF` fields, each of its `q` copies is drawn as its own label (page), with the serial number advancing every `r` copies (every copy when `r` is 0). At most 50 copies of one label are drawn, with a warning. Copies of a label without serial fields are identical and drawn once. Pause, cut, and override are ignored. |

## Graphics

| Command | Status | Notes |
| --- | --- | --- |
| `^GF` | partial | ASCII hex (`A`, and `C` treated as ASCII hex), including compression: `G`–`Y` and `g`–`z` repeat the next nibble, `,` fills the rest of the row with zeros, `!` fills it with `F`, and `:` repeats the previous row. Z64 (`:Z64:<base64>:<crc>`) inflates zlib data. CRC-16/XMODEM is checked and a mismatch warns, then the graphic is still drawn when inflate succeeds. `:B64:` is accepted as raw base64. Binary `^GFB` warns and is skipped. Data is capped at 4 MiB. |

## Planned

DataMatrix, PDF417, MaxiCode, stored graphics (`~DG`, `^XG`), the `^CD` delimiter, additional code pages, downloaded printer fonts (`^A@` font files), `^PO`, and stored formats (`^XF`).

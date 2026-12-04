# ZPL Studio Condensed

Font 0 on a Zebra is a condensed bold proportional face. zplstudio does not ship that typeface. It ships **ZPL Studio Condensed**, built from [Barlow Condensed Bold](https://github.com/google/fonts/tree/main/ofl/barlowcondensed) (SIL Open Font License). The outlines are Barlow's. The advance width of each glyph is scaled, contour and sidebearings together, so a cell 100 dots tall has the width in `widths.csv`. The letterforms are metric-compatible with a calibration table, not identical to the printer.

`OFL.txt` is the license. The reserved name Barlow is not used as the font name. `internal/render/fonts/zplstudio-condensed.ttf` is the generated file the binary embeds.

## Regenerate

```bash
python3 -m pip install -r tools/fontgen/requirements.txt
python3 tools/fontgen/generate.py
```

`generate.py` reads `widths.csv`. A listed character uses that width. Any covered character that is missing uses Barlow's own advance multiplied by `global_factor` (the median of measured width / Barlow width when the CSV has rows, otherwise the factor written in the header).

## Calibrate from a printer

1. Print `calibration.zpl` on a Zebra at 203 dpi (8 dpmm). Each line is one character repeated 20 times at `^A0N,100,100`. The label is wider and longer than a 4×6 inch mark; use continuous media or a wide enough label. Space and non-breaking space leave no ink.
2. Scan the strip at 600 dpi and save the PNG as `testdata/reference/calibration.png`. Crop to the label. Keep the lines in order and the long axis horizontal.
3. Measure and rebuild:

```bash
python3 tools/fontgen/measure.py testdata/reference/calibration.png --scan-dpi 600 --printer-dpi 203
python3 tools/fontgen/generate.py
```

The measurer finds each ink band and takes the character pitch from the column autocorrelation, converted back to printer dots (`scan pixels * 203 / 600`). Those pitches replace the matching CSV rows. `global_factor` becomes the median of measured/Barlow, and every character that was not on the scan is rewritten to Barlow's advance times that factor. Then `generate.py` rebuilds the TTF.

`python3 tools/fontgen/measure.py --self-test` checks pitch detection on a synthetic strip.

There is no reference scan in the repository yet, so the committed `widths.csv` is Barlow's own advances at a 100-dot cell (`global_factor=1`). That is a condensed bold starting point, not a measurement from a Zebra.

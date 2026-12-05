#!/usr/bin/env python3
"""Build ZPL Studio Condensed from Barlow Condensed Bold.

The derived font keeps Barlow's outlines and changes each glyph's advance
width: the contour and sidebearings are scaled on x so the advance matches
tools/fontgen/widths.csv at a 100-dot cell. Characters missing from the CSV
use Barlow's own advance multiplied by the global factor in that file.

This does not copy a Zebra or Monotype outline. Barlow is the only source.
"""

from __future__ import annotations

import csv
import io
import statistics
import sys
from pathlib import Path

from fontTools.pens.recordingPen import DecomposingRecordingPen
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.ttLib import TTFont

from chars import CHARACTERS

ROOT = Path(__file__).resolve().parent
SOURCE = ROOT / "BarlowCondensed-Bold.ttf"
WIDTHS = ROOT / "widths.csv"
CALIBRATION = ROOT / "calibration.zpl"
OUT = ROOT.parents[1] / "internal" / "render" / "fonts" / "zplstudio-condensed.ttf"
OFL_OUT = OUT.parent / "OFL.txt"

FAMILY = "ZPL Studio Condensed"
PS_NAME = "ZPLStudioCondensed"
CELL_DOTS = 100
# Share of a ZPL cell that capitals fill on a Zebra. Keep in step with
# capPerCell in internal/render/font.go.
CAP_PER_CELL = 0.72
# Glyphs whose outline is scaled by this much at most; the rest of the new
# advance goes to the sidebearings. Font 0 draws a hyphen as a short dash with
# room on both sides, not as a bar that fills its cell.
OUTLINE_SCALE_CAP = {"-": 1.6, "\u00ad": 1.6}


def cell_units(font: TTFont) -> float:
    """Font units in one ZPL cell: the cap height is CAP_PER_CELL of it."""
    return font["OS/2"].sCapHeight / CAP_PER_CELL


def barlow_widths(font: TTFont) -> dict[str, float]:
    """Advance of each covered character, in dots, when the cell is 100 dots."""
    cmap = font.getBestCmap() or {}
    hmtx = font["hmtx"]
    unit = cell_units(font)
    out: dict[str, float] = {}
    for ch in CHARACTERS:
        name = cmap.get(ord(ch))
        if name is None:
            continue
        adv, _lsb = hmtx[name]
        out[ch] = adv * CELL_DOTS / unit
    return out


def read_widths(path: Path) -> tuple[float, dict[str, float]]:
    """Return (global_factor, explicit character widths)."""
    if not path.exists():
        return 1.0, {}
    factor = 1.0
    explicit: dict[str, float] = {}
    text = path.read_text(encoding="utf-8")
    for line in text.splitlines():
        raw = line.strip()
        if raw.startswith("#") and "global_factor=" in raw:
            factor = float(raw.split("global_factor=", 1)[1].split()[0])
    with path.open(newline="", encoding="utf-8") as fh:
        rows = csv.DictReader(row for row in fh if not row.lstrip().startswith("#"))
        for row in rows:
            if not row or not row.get("character"):
                continue
            explicit[row["character"]] = float(row["width_at_height_100"])
    return factor, explicit


def resolve_widths(barlow: dict[str, float], factor: float, explicit: dict[str, float]) -> tuple[float, dict[str, float]]:
    """Measured rows win. The factor fills gaps, and is the median ratio when rows exist."""
    ratios = []
    for ch, width in explicit.items():
        base = barlow.get(ch)
        if base and base > 0:
            ratios.append(width / base)
    if ratios:
        factor = statistics.median(ratios)
    resolved = {}
    for ch, base in barlow.items():
        if ch in explicit:
            resolved[ch] = explicit[ch]
        else:
            resolved[ch] = base * factor
    return factor, resolved


def write_widths(path: Path, factor: float, widths: dict[str, float]) -> None:
    lines = [
        "# Advance width in dots when ^A0N,100,100 draws the character.",
        "# global_factor scales Barlow for any character that is not listed.",
        f"# global_factor={factor:.6f}",
        "character,width_at_height_100",
    ]
    sio = io.StringIO()
    writer = csv.writer(sio, lineterminator="\n")
    for ch in CHARACTERS:
        if ch not in widths:
            continue
        writer.writerow([ch, f"{widths[ch]:.4f}"])
    path.write_text("\n".join(lines) + "\n" + sio.getvalue(), encoding="utf-8")


def write_calibration(path: Path) -> None:
    """One ^A0N,100,100 line per character, each glyph repeated 20 times."""
    lines = [
        "^XA",
        "^CI28",
        "^PW1800",
        "^LL" + str(40 + 130 * len(CHARACTERS)),
        "^LH0,0",
        "^FX Calibration strip for ZPL Studio Condensed. Print at 203 dpi, scan at 600 dpi.",
        "^FX Each line is one character, twenty times, cell height 100. Space lines have no ink.",
    ]
    for i, ch in enumerate(CHARACTERS):
        y = 20 + i * 130
        payload = "".join(f"_{b:02X}" for b in (ch * 20).encode("utf-8"))
        lines.append(f"^FO20,{y}^A0N,100,100^FH_^FD{payload}^FS")
    lines.append("^XZ")
    lines.append("")
    path.write_text("\n".join(lines), encoding="utf-8")


def scaled_glyph(glyphset, name: str, sx: float, dx: float = 0.0):
    """Return a simple glyph scaled on x and shifted by dx, or None when the source has no outline."""
    rec = DecomposingRecordingPen(glyphset)
    glyphset[name].draw(rec)
    if not rec.value:
        return None
    pen = TTGlyphPen(None)
    for op, pts in rec.value:
        scaled = tuple((x * sx + dx, y) for x, y in pts)
        if op == "moveTo":
            pen.moveTo(scaled[0])
        elif op == "lineTo":
            pen.lineTo(scaled[0])
        elif op == "curveTo":
            pen.curveTo(*scaled)
        elif op == "qCurveTo":
            pen.qCurveTo(*scaled)
        elif op == "closePath":
            pen.closePath()
        elif op == "endPath":
            pen.endPath()
        else:
            raise SystemExit(f"unsupported path op {op} in {name}")
    glyph = pen.glyph()
    if hasattr(glyph, "removeHinting"):
        glyph.removeHinting()
    return glyph


def rename(font: TTFont) -> None:
    copyright_rec = ""
    for rec in font["name"].names:
        if rec.nameID == 0:
            copyright_rec = rec.toUnicode()
            break
    notice = (
        copyright_rec
        + " Modified as ZPL Studio Condensed: advance widths adjusted, outlines otherwise from Barlow Condensed Bold."
    )
    name = font["name"]
    name.names = []
    rows = {
        0: notice,
        1: FAMILY,
        2: "Bold",
        3: "ZPL Studio Condensed 1.000",
        4: FAMILY,
        5: "Version 1.000",
        6: PS_NAME,
        9: "Jeremy Tribby and contributors. Advance widths modified for zplstudio.",
        10: "Metric-adjusted Barlow Condensed Bold. Not a Zebra or Monotype typeface.",
        13: "This Font Software is licensed under the SIL Open Font License, Version 1.1.",
        14: "http://scripts.sil.org/OFL",
    }
    for name_id, text in rows.items():
        name.setName(text, name_id, 3, 1, 0x409)
        name.setName(text, name_id, 1, 0, 0)


def drop_layout(font: TTFont) -> None:
    for tag in ("DSIG", "GPOS", "GSUB", "GDEF", "fpgm", "prep", "cvt ", "gasp"):
        if tag in font:
            del font[tag]


def retarget(font: TTFont, widths: dict[str, float]) -> None:
    cmap = font.getBestCmap() or {}
    hmtx = font["hmtx"]
    glyf = font["glyf"]
    # Decompose from the untouched outlines so a composite is not scaled twice.
    glyphset = font.getGlyphSet()
    unit = cell_units(font)
    by_glyph: dict[str, float] = {}
    outline_cap: dict[str, float] = {}
    for ch, dots in widths.items():
        name = cmap.get(ord(ch))
        if name is None:
            print(f"warning: {ch!r} is not in the source font", file=sys.stderr)
            continue
        by_glyph[name] = dots * unit / CELL_DOTS
        if ch in OUTLINE_SCALE_CAP:
            outline_cap[name] = OUTLINE_SCALE_CAP[ch]
    rebuilt: dict[str, object] = {}
    metrics: dict[str, tuple[int, int]] = {}
    for name in list(glyf.keys()):
        adv, lsb = hmtx[name]
        if name in by_glyph and adv > 0:
            target = by_glyph[name]
            sx = target / adv
            new_adv = int(round(target))
        else:
            sx = 1.0
            new_adv = adv
        dx = 0.0
        if name in outline_cap and sx > outline_cap[name]:
            # Keep the dash centered in its wider advance.
            sx = outline_cap[name]
            dx = (new_adv - adv * sx) / 2
        new_lsb = int(round(lsb * sx + dx))
        glyph = scaled_glyph(glyphset, name, sx, dx)
        if glyph is not None:
            rebuilt[name] = glyph
        elif hasattr(glyf[name], "removeHinting"):
            glyf[name].removeHinting()
        metrics[name] = (max(new_adv, 0), new_lsb)
    for name, glyph in rebuilt.items():
        glyf[name] = glyph
    for name, pair in metrics.items():
        hmtx[name] = pair
    max_points = 0
    max_contours = 0
    max_advance = 0
    for name in glyf.keys():
        glyph = glyf[name]
        adv, _lsb = hmtx[name]
        max_advance = max(max_advance, adv)
        if glyph.numberOfContours and glyph.numberOfContours > 0 and hasattr(glyph, "coordinates"):
            max_points = max(max_points, len(glyph.coordinates))
            max_contours = max(max_contours, glyph.numberOfContours)
    maxp = font["maxp"]
    maxp.maxPoints = max(max_points, 1)
    maxp.maxContours = max(max_contours, 1)
    maxp.maxCompositePoints = 0
    maxp.maxCompositeContours = 0
    maxp.maxComponentElements = 0
    maxp.maxComponentDepth = 0
    font["hhea"].advanceWidthMax = max_advance
    advances = [hmtx[cmap[ord(ch)]][0] for ch in "ABCDEFGHIJKLMNOPQRSTUVWXYZ" if ord(ch) in cmap]
    if advances:
        font["OS/2"].xAvgCharWidth = int(round(sum(advances) / len(advances)))


def check_names(font: TTFont) -> None:
    # OFL 1.1 condition 3: the reserved name must not be the primary font name.
    for rec in font["name"].names:
        if rec.nameID not in (1, 4, 6, 16, 17):
            continue
        text = rec.toUnicode()
        if "Barlow" in text:
            raise SystemExit(f"reserved name still present in nameID {rec.nameID}: {text}")


def check_advances(font: TTFont, widths: dict[str, float]) -> None:
    cmap = font.getBestCmap() or {}
    hmtx = font["hmtx"]
    unit = cell_units(font)
    for ch, dots in widths.items():
        name = cmap.get(ord(ch))
        if name is None:
            continue
        got = hmtx[name][0] * CELL_DOTS / unit
        if abs(got - dots) > 0.6:
            raise SystemExit(f"{ch!r} advance {got:.2f} != target {dots:.2f}")


def main() -> None:
    font = TTFont(SOURCE)
    base = barlow_widths(font)
    factor, explicit = read_widths(WIDTHS)
    factor, resolved = resolve_widths(base, factor, explicit)
    write_widths(WIDTHS, factor, resolved)
    write_calibration(CALIBRATION)
    # Reload so outline scaling sees the original contours exactly once.
    font = TTFont(SOURCE)
    drop_layout(font)
    retarget(font, resolved)
    rename(font)
    check_names(font)
    OUT.parent.mkdir(parents=True, exist_ok=True)
    font.save(OUT)
    check_advances(TTFont(OUT), resolved)
    ofl = ROOT / "OFL.txt"
    OFL_OUT.write_bytes(ofl.read_bytes())
    print(f"wrote {OUT} ({len(resolved)} widths, global_factor={factor:.4f})")


if __name__ == "__main__":
    main()

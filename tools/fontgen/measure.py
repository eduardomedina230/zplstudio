#!/usr/bin/env python3
"""Measure character pitches from a 600 dpi scan of calibration.zpl.

Print tools/fontgen/calibration.zpl on a Zebra at 203 dpi (8 dpmm) and scan
the strip at 600 dpi. Pass that PNG. Ink bands are matched, in order, to the
characters that leave a mark. Each band's pitch is the lag of its column
autocorrelation, converted back to printer dots.

Space and non-breaking space are not measurable. Every covered character that
was not measured is rewritten to Barlow's advance times the median ratio of
the ones that were, which is the global factor.
"""

from __future__ import annotations

import argparse
import csv
import io
import statistics
import sys
from pathlib import Path

from fontTools.ttLib import TTFont
from PIL import Image

from chars import CHARACTERS, is_measurable
from generate import SOURCE, WIDTHS, barlow_widths, read_widths

ROOT = Path(__file__).resolve().parent


def load_gray(path: Path) -> list[list[int]]:
    img = Image.open(path).convert("L")
    px = img.load()
    w, h = img.size
    return [[1 if px[x, y] < 128 else 0 for x in range(w)] for y in range(h)]


def bands(rows: list[list[int]]) -> list[tuple[int, int]]:
    height = len(rows)
    ink = [sum(row) > 0 for row in rows]
    found = []
    y = 0
    while y < height:
        if not ink[y]:
            y += 1
            continue
        start = y
        while y < height and ink[y]:
            y += 1
        found.append((start, y))
    return found


def pitch_px(rows: list[list[int]], y0: int, y1: int) -> float | None:
    width = len(rows[0])
    cols = [0] * width
    for y in range(y0, y1):
        for x, bit in enumerate(rows[y]):
            cols[x] += bit
    # Drop the quiet margin so the repeating run is what correlates.
    xs = [i for i, v in enumerate(cols) if v]
    if len(xs) < 8:
        return None
    signal = cols[xs[0] : xs[-1] + 1]
    n = len(signal)
    scores: list[tuple[float, int]] = []
    # A 100-dot cell at 203 dpi scanned at 600 dpi is a few hundred pixels tall.
    # Twenty repeats share one run, so the pitch is a small fraction of it.
    for lag in range(4, max(5, n // 8)):
        score = 0.0
        for i in range(n - lag):
            score += signal[i] * signal[i + lag]
        scores.append((score / (n - lag), lag))
    if not scores:
        return None
    best = max(score for score, _lag in scores)
    if best <= 0:
        return None
    # The shortest lag near the peak is the pitch; longer lags are harmonics.
    for score, lag in scores:
        if score >= best * 0.9:
            return float(lag)
    return None


def dots(px: float, scan_dpi: float, printer_dpi: float) -> float:
    return px * printer_dpi / scan_dpi


def write_csv(path: Path, factor: float, widths: dict[str, float]) -> None:
    lines = [
        "# Advance width in dots when ^A0N,100,100 draws the character.",
        "# global_factor scales Barlow for any character that is not listed.",
        f"# global_factor={factor:.6f}",
        "character,width_at_height_100",
    ]
    sio = io.StringIO()
    writer = csv.writer(sio, lineterminator="\n")
    for ch in CHARACTERS:
        if ch in widths:
            writer.writerow([ch, f"{widths[ch]:.4f}"])
    path.write_text("\n".join(lines) + "\n" + sio.getvalue(), encoding="utf-8")


def measure(path: Path, scan_dpi: float, printer_dpi: float) -> dict[str, float]:
    rows = load_gray(path)
    found = bands(rows)
    wanted = [ch for ch in CHARACTERS if is_measurable(ch)]
    if len(found) < len(wanted):
        print(
            f"warning: scan has {len(found)} ink bands, calibration has {len(wanted)} measurable lines",
            file=sys.stderr,
        )
    out = {}
    for ch, (y0, y1) in zip(wanted, found):
        lag = pitch_px(rows, y0, y1)
        if lag is None:
            print(f"warning: no pitch for {ch!r}", file=sys.stderr)
            continue
        out[ch] = dots(lag, scan_dpi, printer_dpi)
    return out


def apply(measured: dict[str, float]) -> None:
    font = TTFont(SOURCE)
    barlow = barlow_widths(font)
    _factor, explicit = read_widths(WIDTHS)
    ratios = []
    for ch, width in measured.items():
        base = barlow.get(ch)
        if base and base > 0 and width > 0:
            ratios.append(width / base)
            explicit[ch] = width
    factor = statistics.median(ratios) if ratios else 1.0
    for ch, base in barlow.items():
        if ch not in measured:
            explicit[ch] = base * factor
    write_csv(WIDTHS, factor, explicit)
    print(f"updated {WIDTHS} ({len(measured)} measured, global_factor={factor:.4f})")


def self_test() -> None:
    """A synthetic strip with a known 30 px pitch must measure as 30 scan pixels."""
    width, pitch, repeats, lines = 800, 30, 20, 3
    height = lines * 40
    img = Image.new("L", (width, height), 255)
    px = img.load()
    for line in range(lines):
        y0 = line * 40 + 5
        for n in range(repeats):
            x0 = 40 + n * pitch
            for y in range(y0, y0 + 20):
                for x in range(x0, x0 + 12):
                    px[x, y] = 0
    raw = [[1 if px[x, y] < 128 else 0 for x in range(width)] for y in range(height)]
    found = bands(raw)
    if len(found) != lines:
        raise SystemExit(f"self-test bands {len(found)}")
    for y0, y1 in found:
        lag = pitch_px(raw, y0, y1)
        if lag is None or abs(lag - pitch) > 1:
            raise SystemExit(f"self-test pitch {lag}")
    print("measure self-test ok")


def main() -> None:
    parser = argparse.ArgumentParser(description="Measure calibration.zpl from a scan")
    parser.add_argument("scan", nargs="?", type=Path, help="600 dpi PNG of the calibration strip")
    parser.add_argument("--scan-dpi", type=float, default=600)
    parser.add_argument("--printer-dpi", type=float, default=203)
    parser.add_argument("--self-test", action="store_true")
    args = parser.parse_args()
    if args.self_test:
        self_test()
        return
    if args.scan is None:
        parser.error("pass a scan PNG, or --self-test")
    apply(measure(args.scan, args.scan_dpi, args.printer_dpi))


if __name__ == "__main__":
    main()

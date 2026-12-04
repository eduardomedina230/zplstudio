"""Characters whose advance widths ZPL Studio Condensed tracks.

Printable ASCII, the Latin-1 letters, and the Spanish punctuation called out
for v0.1. Other Barlow glyphs stay in the font and follow the global factor.
"""

CHARACTERS = (
    [chr(cp) for cp in range(0x20, 0x7F)]
    + [chr(cp) for cp in range(0xA1, 0x100)]
)


def is_measurable(ch: str) -> bool:
    """Space and non-breaking space leave no ink, so a scan cannot time them."""
    return ch not in (" ", "\u00a0")

#!/usr/bin/env python3
"""Regenerate the tab icons from the IAM wordmark.

Source of truth: web/auth-portal/public/brand/iam-wordmark.png — the supplied
logo with its white background cut away (the keyhole stays white).

  python3 scripts/make-favicons.py [path/to/original.png]

Outputs:
  web/auth-portal/public/favicon.ico        16/32/48, transparent wordmark
  web/auth-portal/public/favicon.png        64,  transparent wordmark
  web/auth-portal/public/apple-touch-icon.png 180, blue tile, white wordmark
  deployment/keycloak/themes/iam/login/resources/img/favicon.ico 16/32/48
"""
from collections import deque
from pathlib import Path
import sys

from PIL import Image, ImageDraw

ROOT = Path(__file__).resolve().parents[1]
PUBLIC = ROOT / "web/auth-portal/public"
WORDMARK = PUBLIC / "brand/iam-wordmark.png"
KEYCLOAK_ICON = ROOT / "deployment/keycloak/themes/iam/login/resources/img/favicon.ico"

BRAND_BLUE = (0, 56, 160, 255)


def cut_background(src: Path) -> Image.Image:
    """Flood fill the near-white border so the interior keyhole survives."""
    img = Image.open(src).convert("RGBA")
    w, h = img.size
    px = img.load()

    def white(c):
        r, g, b, a = c
        return a > 200 and r > 235 and g > 235 and b > 235

    seen = bytearray(w * h)
    queue = deque()
    for x in range(w):
        queue.extend(((x, 0), (x, h - 1)))
    for y in range(h):
        queue.extend(((0, y), (w - 1, y)))
    while queue:
        x, y = queue.popleft()
        if not (0 <= x < w and 0 <= y < h):
            continue
        idx = y * w + x
        if seen[idx]:
            continue
        seen[idx] = 1
        if not white(px[x, y]):
            continue
        px[x, y] = (255, 255, 255, 0)
        queue.extend(((x + 1, y), (x - 1, y), (x, y + 1), (x, y - 1)))
    # The keyhole is an enclosed white shape, so the flood fill never reaches
    # it; the logo is blue art on white, so any remaining pure white is a hole
    # and has to become transparent as well (otherwise a white keyhole would be
    # invisible on a white tab and turn solid on the blue badge).
    for x in range(w):
        for y in range(h):
            r, g, b, a = px[x, y]
            if a and r > 240 and g > 240 and b > 240:
                px[x, y] = (255, 255, 255, 0)
    return img.crop(img.getbbox())


def wordmark_icon(mark: Image.Image, size: int, pad: float = 0.08) -> Image.Image:
    target = size * (1 - 2 * pad)
    scale = target / mark.width
    scaled = mark.resize((max(1, round(mark.width * scale)), max(1, round(mark.height * scale))), Image.LANCZOS)
    canvas = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    canvas.alpha_composite(scaled, ((size - scaled.width) // 2, (size - scaled.height) // 2))
    return canvas


def badge_icon(mark: Image.Image, size: int) -> Image.Image:
    """iOS home screen: no transparency, so a blue tile with white letters."""
    inner = int(size * 0.72)
    scale = inner / mark.width
    scaled = mark.resize((round(mark.width * scale), round(mark.height * scale)), Image.LANCZOS)
    white = scaled.copy()
    px = white.load()
    for x in range(white.width):
        for y in range(white.height):
            r, g, b, a = px[x, y]  # noqa: F841 - keep the alpha, recolor RGB
            if a:
                px[x, y] = (255, 255, 255, a)
    canvas = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    draw = ImageDraw.Draw(canvas)
    radius = round(size * 0.22)
    draw.rounded_rectangle([0, 0, size - 1, size - 1], radius=radius, fill=BRAND_BLUE)
    canvas.alpha_composite(white, ((size - white.width) // 2, (size - white.height) // 2))
    return canvas


def main() -> None:
    if len(sys.argv) > 1:
        mark = cut_background(Path(sys.argv[1]))
        WORDMARK.parent.mkdir(parents=True, exist_ok=True)
        mark.save(WORDMARK)
        print(f"wordmark written: {WORDMARK.relative_to(ROOT)} {mark.size}")
    else:
        mark = Image.open(WORDMARK).convert("RGBA")

    icons = {s: wordmark_icon(mark, s) for s in (16, 32, 48, 64)}
    icons[64].save(PUBLIC / "favicon.png")
    icons[48].save(
        PUBLIC / "favicon.ico",
        sizes=[(16, 16), (32, 32), (48, 48)],
        append_images=[icons[16], icons[32]],
    )
    badge_icon(mark, 180).save(PUBLIC / "apple-touch-icon.png")
    icons[32].save(KEYCLOAK_ICON, sizes=[(16, 16), (32, 32), (48, 48)], append_images=[icons[16], icons[48]])
    print("favicons written")


if __name__ == "__main__":
    main()

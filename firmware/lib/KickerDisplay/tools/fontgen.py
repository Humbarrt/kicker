#!/usr/bin/env python3
"""Generates the display fonts (spec 12 §4.1) as C++: src/kicker_display/fonts.cpp.

  python3 tools/fontgen.py          (needs Pillow: pip install pillow)

Text fonts come in two looks (display config look.font, spec 12 §4.1): "pixel" – the Spleen pixel
fonts (BSD 2-clause, fonts/LICENSE-spleen.txt) as they are, crisp 1-bit glyphs, with a bullet (•)
added where a size lacks one – and "smooth" – Inter SemiBold at the same line heights. The score digits are Inter Bold (SIL OFL 1.1, fonts/LICENSE-inter.txt) drawn at many
heights and thresholded to 1 bit, with tabular (equal) widths so a changing score doesn't move.
Color screens get anti-aliased versions in a later step.
"""
import os
from PIL import Image, ImageDraw, ImageFont

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(HERE)
FONTS = os.path.join(ROOT, "fonts")
OUT = os.path.join(ROOT, "src", "kicker_display", "fonts.cpp")

# Latin-1 and Latin Extended-A (German, French, Spanish, Polish, Turkish, Czech, …), the ellipsis.
TEXT_CHARS = [c for c in range(0x20, 0x7F)] + [c for c in range(0xA0, 0x180)] + [0x2022, 0x2026]
SMOOTH_LINES = [8, 12, 16, 24, 32, 48]  # line heights of the smooth fonts (the pixel fonts end at 32)
TEXT_FONTS = ["spleen-5x8", "spleen-6x12", "spleen-8x16", "spleen-12x24", "spleen-16x32"]
DIGITS = "0123456789:-"
DIGIT_HEIGHTS = [10, 12, 14, 16, 18, 20, 24, 28, 32, 36, 40, 48, 56, 64, 72, 80, 96, 112, 128]


class Glyph:
    def __init__(self, cp, w, h, xoff, top, adv, rows):
        self.cp, self.w, self.h, self.xoff, self.top, self.adv, self.rows = cp, w, h, xoff, top, adv, rows


def read_bdf(path):
    """Spleen BDF: returns (ascent, descent, glyphs by code point)."""
    glyphs, ascent, descent = {}, 0, 0
    with open(path, encoding="latin-1") as f:
        lines = f.read().splitlines()
    i = 0
    while i < len(lines):
        p = lines[i].split()
        if p and p[0] == "FONT_ASCENT":
            ascent = int(p[1])
        elif p and p[0] == "FONT_DESCENT":
            descent = int(p[1])
        elif p and p[0] == "STARTCHAR":
            cp = w = h = xoff = yoff = adv = None
            rows = []
            i += 1
            while lines[i] != "ENDCHAR":
                q = lines[i].split()
                if q[0] == "ENCODING":
                    cp = int(q[1])
                elif q[0] == "DWIDTH":
                    adv = int(q[1])
                elif q[0] == "BBX":
                    w, h, xoff, yoff = map(int, q[1:5])
                elif q[0] == "BITMAP":
                    for k in range(h):
                        v = int(lines[i + 1 + k], 16)
                        nbits = len(lines[i + 1 + k]) * 4
                        rows.append([(v >> (nbits - 1 - x)) & 1 for x in range(w)])
                    i += h
                i += 1
            glyphs[cp] = Glyph(cp, w, h, xoff, yoff + h, adv, rows)
        i += 1
    return ascent, descent, glyphs


def add_bullet(ascent, glyphs):
    """A round dot at the middle of the x-height, for pixel sizes without one."""
    if 0x2022 in glyphs or ord("x") not in glyphs:
        return
    x = glyphs[ord("x")]
    adv = glyphs[ord("x")].adv
    d = max(2, adv // 3)
    rows = [[1] * d for _ in range(d)]
    if d >= 4:  # round the corners
        rows[0][0] = rows[0][-1] = rows[-1][0] = rows[-1][-1] = 0
    top = x.top - (x.h - d) // 2
    glyphs[0x2022] = Glyph(0x2022, d, d, (adv - d) // 2, top, adv, rows)


def render_smooth(path, line):
    """Inter at a line height: (ascent, descent, glyphs), 4-bit coverage (0–15) per pixel."""
    size = line
    while size > 4:
        font = ImageFont.truetype(path, size)
        a, d = font.getmetrics()
        if a + d <= line:
            break
        size -= 1
    a, d = font.getmetrics()
    glyphs = {}
    for cp in TEXT_CHARS:
        ch = chr(cp)
        l, t, r, b = font.getbbox(ch, anchor="ls")
        adv = int(round(font.getlength(ch)))
        if r <= l or b <= t:  # a space: at least a quarter of the line (Inter's is narrow when small)
            glyphs[cp] = Glyph(cp, 0, 0, 0, 0, max(adv, (line + 2) // 4), [])
            continue
        w, h = r - l, b - t
        img = Image.new("L", (w, h), 0)
        ImageDraw.Draw(img).text((-l, -t), ch, font=font, fill=255, anchor="ls")
        rows = [[alpha(img.getpixel((x, y))) for x in range(w)] for y in range(h)]
        glyphs[cp] = Glyph(cp, w, h, l, -t, adv, rows)
    return a, d, glyphs


def render_digits(path, cap):
    """Inter digits with the cap height of '0' = cap px, 4-bit coverage; returns (ascent, glyphs)."""
    size = cap
    while True:  # the font size whose '0' is cap pixels tall
        font = ImageFont.truetype(path, size)
        l, t, r, b = font.getbbox("0", anchor="ls")
        if b - t >= cap:
            break
        size += 1
    glyphs = {}
    adv = max(int(round(font.getlength(c))) for c in "0123456789")
    for ch in DIGITS:
        l, t, r, b = font.getbbox(ch, anchor="ls")
        w, h = max(1, r - l), max(1, b - t)
        img = Image.new("L", (w, h), 0)
        ImageDraw.Draw(img).text((-l, -t), ch, font=font, fill=255, anchor="ls")
        rows = [[alpha(img.getpixel((x, y))) for x in range(w)] for y in range(h)]
        a = adv if ch.isdigit() else int(round(font.getlength(ch)))
        xoff = (a - w) // 2 if ch.isdigit() else l  # centred in the tabular width
        glyphs[ord(ch)] = Glyph(ord(ch), w, h, xoff, -t, a, rows)
    return cap, glyphs


def alpha(v):
    """8-bit coverage → 4 bits. A mono screen draws 8 and up (the same pixels as a 50 % threshold)."""
    return int(v / 17 + 0.5)


def emit(name, ascent, descent, line, glyphs, cps, out, data, bpp=1):
    present = [g for g in (glyphs.get(c) for c in cps) if g is not None]
    out.append(f"const Glyph {name}_glyphs[] = {{")
    for g in present:
        off = len(data)
        for row in g.rows:
            if bpp == 4:  # two pixels a byte, the left one in the high nibble
                for x in range(0, g.w, 2):
                    data.append((row[x] << 4) | (row[x + 1] if x + 1 < g.w else 0))
                continue
            for x in range(0, g.w, 8):
                byte = 0
                for k in range(8):
                    if x + k < g.w and row[x + k]:
                        byte |= 0x80 >> k
                data.append(byte)
        out.append(f"\t{{0x{g.cp:04X}, {g.w}, {g.h}, {g.xoff}, {g.top}, {g.adv}, {off}}},")
    out.append("};")
    return f"{{\"{name}\", {name}_bits, {name}_glyphs, {len(present)}, {bpp}, {ascent}, {descent}, {line}}}"


def main():
    out, fonts_text, fonts_smooth, fonts_digits = [], [], [], []
    for line in SMOOTH_LINES:
        ascent, descent, glyphs = render_smooth(os.path.join(FONTS, "Inter-SemiBold.otf"), line)
        name = f"inter_{line}"
        data, body = [], []
        decl = emit(name, ascent, descent, line, glyphs, TEXT_CHARS, body, data, bpp=4)
        out.append(f"static const uint8_t {name}_bits[] = {{{', '.join(str(b) for b in data) or '0'}}};")
        out += [l.replace("const Glyph", "static const Glyph", 1) if l.startswith("const Glyph") else l for l in body]
        fonts_smooth.append(decl)
    for f in TEXT_FONTS:
        ascent, descent, glyphs = read_bdf(os.path.join(FONTS, f + ".bdf"))
        add_bullet(ascent, glyphs)
        name = f.replace("-", "_")
        data = []
        body = []
        decl = emit(name, ascent, descent, ascent + descent, glyphs, TEXT_CHARS, body, data)
        out.append(f"static const uint8_t {name}_bits[] = {{{', '.join(str(b) for b in data)}}};")
        out += [l.replace("const Glyph", "static const Glyph", 1) if l.startswith("const Glyph") else l for l in body]
        fonts_text.append(decl)
    for cap in DIGIT_HEIGHTS:
        ascent, glyphs = render_digits(os.path.join(FONTS, "Inter-Bold.otf"), cap)
        name = f"digits_{cap}"
        data, body = [], []
        decl = emit(name, ascent, 0, cap, glyphs, [ord(c) for c in DIGITS], body, data, bpp=4)
        out.append(f"static const uint8_t {name}_bits[] = {{{', '.join(str(b) for b in data)}}};")
        out += [l.replace("const Glyph", "static const Glyph", 1) if l.startswith("const Glyph") else l for l in body]
        fonts_digits.append(decl)
    with open(OUT, "w") as f:
        f.write("// Generated by tools/fontgen.py – do not edit. Spleen (BSD 2-clause) and Inter (SIL OFL 1.1),\n")
        f.write("// see fonts/LICENSE-*.txt.\n#include \"Font.h\"\n\nnamespace kd {\n\n")
        f.write("\n".join(out))
        f.write("\n\nconst Font kTextFonts[] = {\n\t" + ",\n\t".join(fonts_text) + "};\n")
        f.write(f"const int kTextFontCount = {len(fonts_text)};\n")
        f.write("const Font kSmoothFonts[] = {\n\t" + ",\n\t".join(fonts_smooth) + "};\n")
        f.write(f"const int kSmoothFontCount = {len(fonts_smooth)};\n")
        f.write("const Font kDigitFonts[] = {\n\t" + ",\n\t".join(fonts_digits) + "};\n")
        f.write(f"const int kDigitFontCount = {len(fonts_digits)};\n\n}} // namespace kd\n")
    print("wrote", OUT, os.path.getsize(OUT) // 1024, "KB")


if __name__ == "__main__":
    main()

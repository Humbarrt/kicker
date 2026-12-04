#include "Text.h"

namespace kd {

const Glyph* Font::find(uint32_t cp) const {
	int lo = 0, hi = count - 1;
	while (lo <= hi) {
		int mid = (lo + hi) / 2;
		if (glyphs[mid].cp == cp) return &glyphs[mid];
		if (glyphs[mid].cp < cp)
			lo = mid + 1;
		else
			hi = mid - 1;
	}
	return nullptr;
}

uint32_t nextCodePoint(const std::string& s, size_t& i) {
	auto b = [&](size_t k) { return (uint8_t)s[k]; };
	uint8_t c = b(i);
	int n = c < 0x80 ? 0 : (c & 0xE0) == 0xC0 ? 1 : (c & 0xF0) == 0xE0 ? 2 : (c & 0xF8) == 0xF0 ? 3 : -1;
	if (n < 0 || i + n >= s.size() + (n == 0 ? 1 : 0)) {
		i++;
		return 0xFFFD;
	}
	uint32_t cp = n == 0 ? c : c & (0x3F >> n);
	for (int k = 1; k <= n; k++) {
		if ((b(i + k) & 0xC0) != 0x80) {
			i++;
			return 0xFFFD;
		}
		cp = cp << 6 | (b(i + k) & 0x3F);
	}
	i += n + 1;
	return cp;
}

static const Glyph* glyph(const Font& f, uint32_t cp) {
	const Glyph* g = f.find(cp);
	return g ? g : f.find('?');
}

int textWidth(const Font& f, const std::string& s) {
	int w = 0;
	for (size_t i = 0; i < s.size();) {
		const Glyph* g = glyph(f, nextCodePoint(s, i));
		if (g) w += g->adv;
	}
	return w;
}

// a glyph pixel: 1 bit, or 4-bit coverage (0–15)
static int coverage(const Font& f, const Glyph* g, int x, int y) {
	if (x < 0 || y < 0 || x >= g->w || y >= g->h) return 0;
	const uint8_t* p = f.bits + g->off;
	if (f.bpp == 4) {
		uint8_t b = p[y * ((g->w + 1) / 2) + x / 2];
		return x & 1 ? b & 0x0F : b >> 4;
	}
	return p[y * ((g->w + 7) / 8) + x / 8] & (0x80 >> (x & 7)) ? 15 : 0;
}

static bool antialias = true;
void setAntialias(bool on) { antialias = on; }

// a pixel of text with coverage a (0–15): blended, or – without anti-aliasing – on from 8
static void plot(Canvas& c, int x, int y, Color col, int a) {
	if (!antialias) a = a >= 8 ? 15 : 0;
	if (a) c.blend(x, y, col, a);
}

int drawText(Canvas& c, const Font& f, int x, int y, const std::string& s, Color col) {
	int x0 = x;
	for (size_t i = 0; i < s.size();) {
		const Glyph* g = glyph(f, nextCodePoint(s, i));
		if (!g) continue;
		for (int yy = 0; yy < g->h; yy++)
			for (int xx = 0; xx < g->w; xx++) {
				int a = coverage(f, g, xx, yy);
				if (a) plot(c, x + g->xoff + xx, y - g->top + yy, col, a);
			}
		x += g->adv;
	}
	return x - x0;
}

// Drawn `scale` times as big: the pixel font as blocks (that's its look), the anti-aliased fonts
// smoothly – their coverage interpolated between the pixels (bilinear), the edges sharpened again.
int drawText(Canvas& c, const Font& f, int x, int y, const std::string& s, Color col, int scale) {
	if (scale <= 1) return drawText(c, f, x, y, s, col);
	int x0 = x;
	for (size_t i = 0; i < s.size();) {
		const Glyph* g = glyph(f, nextCodePoint(s, i));
		if (!g) continue;
		int gx = x + g->xoff * scale, gy = y - g->top * scale;
		if (f.bpp == 1) {
			for (int yy = 0; yy < g->h; yy++)
				for (int xx = 0; xx < g->w; xx++)
					if (coverage(f, g, xx, yy)) c.fillRect(gx + xx * scale, gy + yy * scale, scale, scale, col);
		} else {
			for (int ty = -scale; ty < (g->h + 1) * scale; ty++)
				for (int tx = -scale; tx < (g->w + 1) * scale; tx++) {
					// the target pixel's centre in glyph pixels, from their centres
					float sx = (tx + 0.5f) / scale - 0.5f, sy = (ty + 0.5f) / scale - 0.5f;
					int ix = sx < 0 ? -1 : (int)sx, iy = sy < 0 ? -1 : (int)sy;
					float fx = sx - ix, fy = sy - iy;
					float a = coverage(f, g, ix, iy) * (1 - fx) * (1 - fy) + coverage(f, g, ix + 1, iy) * fx * (1 - fy) +
					          coverage(f, g, ix, iy + 1) * (1 - fx) * fy + coverage(f, g, ix + 1, iy + 1) * fx * fy;
					// interpolation spreads an edge over `scale` pixels; steepen it back to about
					// one pixel, so big text stays crisp instead of washed out
					a = (a - 7.5f) * scale + 7.5f;
					int ai = a <= 0 ? 0 : a >= 15 ? 15 : (int)(a + 0.5f);
					if (ai) plot(c, gx + tx, gy + ty, col, ai);
				}
		}
		x += g->adv * scale;
	}
	return x - x0;
}

BigText bigText(const std::string& s, int w, int h, bool smooth) {
	const Font* fonts = smooth ? kSmoothFonts : kTextFonts;
	int nf = smooth ? kSmoothFontCount : kTextFontCount;
	BigText best{&fonts[0], 1, 1, {s, ""}};
	int bestH = 0;
	for (int scale = 1; scale <= 6; scale++)
		for (int i = 0; i < nf; i++) {
			// the smooth fonts are only scaled up from the biggest one: a small one scaled up
			// looks lumpy (the pixel font is meant to look blocky, any size goes)
			if (smooth && scale > 1 && i < nf - 1) continue;
			const Font& f = fonts[i];
			int lh = f.lineHeight * scale;
			if (lh > bestH && lh <= h && textWidth(f, s) * scale <= w) { // one line
				best = BigText{&f, scale, 1, {s, ""}};
				bestH = lh;
			}
			if (lh > bestH && 2 * lh <= h) { // two lines, nothing cut off
				std::string l[3];
				int n = wrapText(f, s, w / scale, l, 3);
				if (n == 2 && l[0] + " " + l[1] == s) {
					best = BigText{&f, scale, 2, {l[0], l[1]}};
					bestH = lh;
				}
			}
		}
	return best;
}

std::string fitText(const Font& f, const std::string& s, int max) {
	if (textWidth(f, s) <= max) return s;
	std::string ell = f.find(0x2026) ? "\xE2\x80\xA6" : "..";
	int ew = textWidth(f, ell);
	std::string out;
	for (size_t i = 0; i < s.size();) {
		size_t start = i;
		nextCodePoint(s, i);
		std::string next = out + s.substr(start, i - start);
		if (textWidth(f, next) + ew > max) break;
		out = next;
	}
	while (!out.empty() && out.back() == ' ') out.pop_back();
	return out + ell;
}

int wrapText(const Font& f, const std::string& s, int max, std::string* out, int lines) {
	int n = 0;
	size_t i = 0;
	while (i < s.size() && n < lines) {
		while (i < s.size() && s[i] == ' ') i++;
		if (n == lines - 1) { // the last line takes the rest
			out[n++] = fitText(f, s.substr(i), max);
			break;
		}
		size_t lastSpace = std::string::npos, j = i;
		std::string line;
		while (j < s.size()) {
			size_t k = j;
			nextCodePoint(s, k);
			if (textWidth(f, s.substr(i, k - i)) > max) break;
			if (s[j] == ' ') lastSpace = j;
			j = k;
		}
		if (j >= s.size()) {
			out[n++] = s.substr(i);
			i = j;
			break;
		}
		size_t end = lastSpace != std::string::npos && lastSpace > i ? lastSpace : j;
		if (end == i) end = j; // a single long word
		out[n++] = s.substr(i, end - i);
		i = end;
	}
	return n;
}

const Font& textFont(int h, bool smooth) {
	const Font* fonts = smooth ? kSmoothFonts : kTextFonts;
	int n = smooth ? kSmoothFontCount : kTextFontCount;
	const Font* best = &fonts[0];
	for (int i = 0; i < n; i++)
		if (fonts[i].lineHeight <= h) best = &fonts[i];
	return *best;
}

const Font& digitFont(int h, int w, const std::string& s) {
	const Font* best = &kDigitFonts[0];
	for (int i = 0; i < kDigitFontCount; i++)
		if (kDigitFonts[i].ascent <= h && textWidth(kDigitFonts[i], s) <= w) best = &kDigitFonts[i];
	return *best;
}

} // namespace kd

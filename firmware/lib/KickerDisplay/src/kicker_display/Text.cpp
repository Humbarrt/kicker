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

int drawText(Canvas& c, const Font& f, int x, int y, const std::string& s, Color col) {
	int x0 = x;
	for (size_t i = 0; i < s.size();) {
		const Glyph* g = glyph(f, nextCodePoint(s, i));
		if (!g) continue;
		const uint8_t* p = f.bits + g->off;
		int stride = (g->w + 7) / 8;
		for (int yy = 0; yy < g->h; yy++)
			for (int xx = 0; xx < g->w; xx++)
				if (p[yy * stride + xx / 8] & (0x80 >> (xx & 7))) c.set(x + g->xoff + xx, y - g->top + yy, col);
		x += g->adv;
	}
	return x - x0;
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

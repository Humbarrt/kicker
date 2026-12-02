#include "Canvas.h"

#include <stdlib.h>

namespace kd {

static int hexval(char c) {
	if (c >= '0' && c <= '9') return c - '0';
	if (c >= 'a' && c <= 'f') return c - 'a' + 10;
	if (c >= 'A' && c <= 'F') return c - 'A' + 10;
	return -1;
}

Color Color::hex(const char* s, Color fallback) {
	if (!s || s[0] != '#' || strlen(s) != 7) return fallback;
	int v[6];
	for (int i = 0; i < 6; i++) {
		v[i] = hexval(s[i + 1]);
		if (v[i] < 0) return fallback;
	}
	return rgb(v[0] * 16 + v[1], v[2] * 16 + v[3], v[4] * 16 + v[5]);
}

void Canvas::clear(Color c) {
	fillRect(0, 0, w_, h_, c);
}

void Canvas::fillRect(int x, int y, int w, int h, Color c) {
	for (int yy = y; yy < y + h; yy++)
		for (int xx = x; xx < x + w; xx++) set(xx, yy, c);
}

void Canvas::rect(int x, int y, int w, int h, Color c) {
	fillRect(x, y, w, 1, c);
	fillRect(x, y + h - 1, w, 1, c);
	fillRect(x, y, 1, h, c);
	fillRect(x + w - 1, y, 1, h, c);
}

MonoCanvas::MonoCanvas(int w, int h) : Canvas(w, h) {
	mono_ = true;
	buf_ = (uint8_t*)calloc(bufferSize(), 1);
}

MonoCanvas::~MonoCanvas() { free(buf_); }

void MonoCanvas::set(int x, int y, Color c) {
	if (!in(x, y)) return;
	bool on = c.light() && !(c.dim && ((x + y) & 1));
	uint8_t& b = buf_[(y / 8) * w_ + x];
	if (on)
		b |= 1 << (y & 7);
	else
		b &= ~(1 << (y & 7));
}

Color MonoCanvas::get(int x, int y) const {
	if (!in(x, y)) return Color{0, 0, 0, false};
	bool on = buf_[(y / 8) * w_ + x] & (1 << (y & 7));
	return on ? Color::rgb(255, 255, 255) : Color::rgb(0, 0, 0);
}

void MonoCanvas::clear(Color c) {
	if (!c.dim) {
		memset(buf_, c.light() ? 0xFF : 0, bufferSize());
		return;
	}
	Canvas::clear(c);
}

Rgb565Canvas::Rgb565Canvas(int w, int h) : Canvas(w, h) { buf_ = (uint16_t*)calloc(w * h, 2); }

Rgb565Canvas::~Rgb565Canvas() { free(buf_); }

void Rgb565Canvas::set(int x, int y, Color c) {
	if (!in(x, y)) return;
	uint8_t r = c.r, g = c.g, b = c.b;
	if (c.dim) r /= 2, g /= 2, b /= 2;
	buf_[y * w_ + x] = (uint16_t)((r >> 3) << 11 | (g >> 2) << 5 | (b >> 3));
}

Color Rgb565Canvas::get(int x, int y) const {
	if (!in(x, y)) return Color{0, 0, 0, false};
	uint16_t v = buf_[y * w_ + x];
	uint8_t r = (v >> 11) & 0x1F, g = (v >> 5) & 0x3F, b = v & 0x1F;
	return Color::rgb((r << 3) | (r >> 2), (g << 2) | (g >> 4), (b << 3) | (b >> 2));
}

} // namespace kd

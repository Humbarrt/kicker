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

void Canvas::line(int x0, int y0, int x1, int y1, Color c) {
	int dx = x1 > x0 ? x1 - x0 : x0 - x1, sx = x0 < x1 ? 1 : -1;
	int dy = y1 > y0 ? y0 - y1 : y1 - y0, sy = y0 < y1 ? 1 : -1;
	int err = dx + dy;
	for (;;) {
		set(x0, y0, c);
		if (x0 == x1 && y0 == y1) return;
		int e2 = 2 * err;
		if (e2 >= dy) err += dy, x0 += sx;
		if (e2 <= dx) err += dx, y0 += sy;
	}
}

// rings and discs by distance, so thick rings have no holes
void Canvas::circle(int cx, int cy, int r, Color c, int thick) {
	if (r < 0) return;
	int in = r - thick < 0 ? 0 : r - thick;
	long ro = (long)r * r + r, ri = (long)in * in + in;
	int y0 = cy - r < 0 ? 0 : cy - r, y1 = cy + r >= h_ ? h_ - 1 : cy + r;
	int x0 = cx - r < 0 ? 0 : cx - r, x1 = cx + r >= w_ ? w_ - 1 : cx + r;
	for (int y = y0; y <= y1; y++)
		for (int x = x0; x <= x1; x++) {
			long d = (long)(x - cx) * (x - cx) + (long)(y - cy) * (y - cy);
			if (d <= ro && (thick >= r + 1 || d > ri)) set(x, y, c);
		}
}

void Canvas::disc(int cx, int cy, int r, Color c) { circle(cx, cy, r, c, r + 1); }

void Canvas::blend(int x, int y, Color c, int a) {
	if (a <= 0) return;
	if (a >= 15 || mono()) {
		if (a >= 8) set(x, y, c);
		return;
	}
	Color d = get(x, y);
	auto mix = [a](int from, int to) { return (uint8_t)(from + (to - from) * a / 15); };
	set(x, y, Color::rgb(mix(d.r, c.r), mix(d.g, c.g), mix(d.b, c.b)));
}

void Canvas::invert(int x, int y, int w, int h) {
	for (int j = y; j < y + h; j++)
		for (int i = x; i < x + w; i++) {
			if (!in(i, j)) continue;
			Color c = get(i, j);
			set(i, j, Color::rgb(255 - c.r, 255 - c.g, 255 - c.b));
		}
}

View::View(Canvas& t, int dx, int dy, int cx, int cy, int cw, int ch)
    : Canvas(t.width(), t.height()), t_(t), dx_(dx), dy_(dy), cx_(cx), cy_(cy), cw_(cw), ch_(ch) {
	mono_ = t.mono();
}
View::View(Canvas& t, int dx, int dy) : View(t, dx, dy, 0, 0, t.width(), t.height()) {}

View View::inset(Canvas& t, int x, int y, int w, int h) {
	View v(t, x, y, x, y, w, h);
	v.w_ = w, v.h_ = h;
	return v;
}

void View::set(int x, int y, Color c) {
	x += dx_, y += dy_;
	if (!clipped(x, y)) t_.set(x, y, c);
}
Color View::get(int x, int y) const {
	x += dx_, y += dy_;
	return clipped(x, y) || x < 0 || y < 0 || x >= t_.width() || y >= t_.height() ? Color::rgb(0, 0, 0) : t_.get(x, y);
}
void View::clear(Color c) { t_.fillRect(cx_, cy_, cw_, ch_, c); }

} // namespace kd

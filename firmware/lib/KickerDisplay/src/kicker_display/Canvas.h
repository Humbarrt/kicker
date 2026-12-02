// What the display core draws on (spec 12 §4.1): a framebuffer in the screen's pixel format.
#pragma once
#include <stdint.h>
#include <string.h>

namespace kd {

struct Color {
	uint8_t r, g, b;
	bool dim; // mono: drawn as a 50 % dither pattern

	static Color rgb(uint8_t r, uint8_t g, uint8_t b) { return Color{r, g, b, false}; }
	// parse "#rrggbb"; fallback if it isn't one
	static Color hex(const char* s, Color fallback);
	bool light() const { return (r * 299 + g * 587 + b * 114) / 1000 >= 128; }
};

class Canvas {
public:
	Canvas(int w, int h) : w_(w), h_(h) {}
	virtual ~Canvas() {}
	int width() const { return w_; }
	int height() const { return h_; }
	bool mono() const { return mono_; }

	virtual void set(int x, int y, Color c) = 0;
	virtual Color get(int x, int y) const = 0;
	virtual void clear(Color c);
	void fillRect(int x, int y, int w, int h, Color c);
	void rect(int x, int y, int w, int h, Color c); // outline

protected:
	int w_, h_;
	bool mono_ = false;
	bool in(int x, int y) const { return x >= 0 && y >= 0 && x < w_ && y < h_; }
};

// 1 bit per pixel in SSD1306 page order: byte (x, page) holds 8 rows, bit 0 on top. On = light.
class MonoCanvas : public Canvas {
public:
	MonoCanvas(int w, int h);
	~MonoCanvas();
	void set(int x, int y, Color c) override;
	Color get(int x, int y) const override;
	void clear(Color c) override;
	const uint8_t* buffer() const { return buf_; }
	int bufferSize() const { return w_ * ((h_ + 7) / 8); }

private:
	uint8_t* buf_;
};

// RGB565, one uint16_t per pixel, row by row.
class Rgb565Canvas : public Canvas {
public:
	Rgb565Canvas(int w, int h);
	~Rgb565Canvas();
	void set(int x, int y, Color c) override;
	Color get(int x, int y) const override;
	const uint16_t* buffer() const { return buf_; }

private:
	uint16_t* buf_;
};

} // namespace kd

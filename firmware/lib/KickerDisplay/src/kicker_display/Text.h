// Text on the canvas (spec 12 §4.1): UTF-8, measuring, shortening with "…", wrapping.
#pragma once
#include <string>

#include "Canvas.h"
#include "Font.h"

namespace kd {

// next code point of UTF-8 text; advances i. Broken sequences become U+FFFD ('?' on screen).
uint32_t nextCodePoint(const std::string& s, size_t& i);

int textWidth(const Font& f, const std::string& s);
// draws s with its baseline at y; returns the width
int drawText(Canvas& c, const Font& f, int x, int y, const std::string& s, Color col);
// Anti-aliasing of the 4-bit fonts (Inter, the digits): on for the look "smooth" only; off, they
// are drawn hard like the pixel font (coverage 8 and up). Set by the display before it draws.
void setAntialias(bool on);
// the same, every pixel drawn as scale × scale (big text on big screens)
int drawText(Canvas& c, const Font& f, int x, int y, const std::string& s, Color col, int scale);
// s shortened with "…" to fit max pixels (unchanged if it fits)
std::string fitText(const Font& f, const std::string& s, int max);
// s in at most `lines` lines of max pixels, words wrapped, the last line shortened
int wrapText(const Font& f, const std::string& s, int max, std::string* out, int lines);

// the largest text font whose line height is at most h (the smallest one if none fits); smooth =
// Inter instead of the pixel font
const Font& textFont(int h, bool smooth = false);
// the largest score font whose digits are at most h tall and s at most w wide
const Font& digitFont(int h, int w, const std::string& s);

// The biggest a text can be in a box: a font, drawn `scale` times as big (the fonts end at 32 px),
// on one line or – when that is bigger – two.
struct BigText {
	const Font* f;
	int scale;
	int lines;          // 1 or 2
	std::string line[2];
	int height() const { return f->lineHeight * scale * lines; }
};
BigText bigText(const std::string& s, int w, int h, bool smooth);

} // namespace kd

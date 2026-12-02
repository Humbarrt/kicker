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
// s shortened with "…" to fit max pixels (unchanged if it fits)
std::string fitText(const Font& f, const std::string& s, int max);
// s in at most `lines` lines of max pixels, words wrapped, the last line shortened
int wrapText(const Font& f, const std::string& s, int max, std::string* out, int lines);

// the largest text font whose line height is at most h (the smallest one if none fits); smooth =
// Inter instead of the pixel font
const Font& textFont(int h, bool smooth = false);
// the largest score font whose digits are at most h tall and s at most w wide
const Font& digitFont(int h, int w, const std::string& s);

} // namespace kd

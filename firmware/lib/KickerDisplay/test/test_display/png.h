// A tiny deterministic PNG writer for the snapshot tests (uncompressed deflate blocks): the same
// canvas always gives the same bytes, so a snapshot is compared byte for byte.
#pragma once
#include <stdint.h>

#include <string>
#include <vector>

#include "Canvas.h"

inline uint32_t pngCrc(const uint8_t* p, size_t n, uint32_t c = 0xFFFFFFFF) {
	for (size_t i = 0; i < n; i++) {
		c ^= p[i];
		for (int k = 0; k < 8; k++) c = c & 1 ? 0xEDB88320 ^ (c >> 1) : c >> 1;
	}
	return c;
}

inline std::vector<uint8_t> encodePNG(const kd::Canvas& c) {
	int w = c.width(), h = c.height();
	std::vector<uint8_t> raw;
	for (int y = 0; y < h; y++) {
		raw.push_back(0); // filter: none
		for (int x = 0; x < w; x++) {
			kd::Color px = c.get(x, y);
			raw.push_back(px.r), raw.push_back(px.g), raw.push_back(px.b);
		}
	}
	std::vector<uint8_t> z = {0x78, 0x01};
	for (size_t o = 0; o < raw.size() || o == 0; o += 65535) {
		size_t n = raw.size() - o < 65535 ? raw.size() - o : 65535;
		z.push_back(o + n >= raw.size() ? 1 : 0);
		z.push_back(n & 0xFF), z.push_back(n >> 8), z.push_back(~n & 0xFF), z.push_back((~n >> 8) & 0xFF);
		z.insert(z.end(), raw.begin() + o, raw.begin() + o + n);
		if (o + n >= raw.size()) break;
	}
	uint32_t a = 1, b = 0;
	for (uint8_t v : raw) a = (a + v) % 65521, b = (b + a) % 65521;
	uint32_t adler = b << 16 | a;
	for (int k = 3; k >= 0; k--) z.push_back(adler >> (8 * k));

	std::vector<uint8_t> out = {0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'};
	auto be32 = [&](uint32_t v) { for (int k = 3; k >= 0; k--) out.push_back(v >> (8 * k)); };
	auto chunk = [&](const char* type, const std::vector<uint8_t>& d) {
		be32(d.size());
		size_t start = out.size();
		out.insert(out.end(), type, type + 4);
		out.insert(out.end(), d.begin(), d.end());
		be32(pngCrc(out.data() + start, out.size() - start) ^ 0xFFFFFFFF);
	};
	std::vector<uint8_t> ihdr;
	for (int k = 3; k >= 0; k--) ihdr.push_back(w >> (8 * k));
	for (int k = 3; k >= 0; k--) ihdr.push_back(h >> (8 * k));
	ihdr.insert(ihdr.end(), {8, 2, 0, 0, 0}); // 8 bit, RGB
	chunk("IHDR", ihdr);
	chunk("IDAT", z);
	chunk("IEND", {});
	return out;
}

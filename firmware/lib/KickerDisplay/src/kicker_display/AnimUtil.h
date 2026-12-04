// Small helpers shared by the animations (Anim.cpp, AnimMore.cpp).
#pragma once
#include <math.h>
#include <stdint.h>

#include "Canvas.h"

namespace kd {

static const Color kBlack = Color::rgb(0, 0, 0);
static const Color kWhite = Color::rgb(255, 255, 255);
static const uint32_t kSeed = 0x5EED2026;

static inline float clamp01(float x) { return x < 0 ? 0 : x > 1 ? 1 : x; }
static inline float easeOut(float x) { return 1 - (1 - x) * (1 - x) * (1 - x); }
static inline float easeIn(float x) { return x * x * x; }
static inline float easeInOut(float x) { return x < 0.5f ? 4 * x * x * x : 1 - powf(-2 * x + 2, 3) / 2; }
// 0 → 1 between ms a and b
static inline float span(uint32_t t, uint32_t a, uint32_t b) { return clamp01((float)((int)t - (int)a) / (float)(b - a)); }

// a small hash: the same particle gets the same numbers in every frame
static inline uint32_t hash(uint32_t a, uint32_t b) {
	uint32_t h = a * 0x9E3779B1u ^ (b + 0x7F4A7C15u + (a << 6) + (a >> 2));
	h ^= h >> 15;
	h *= 0x2C1B3C6Du;
	h ^= h >> 12;
	return h;
}
static inline float unit(uint32_t h) { return (float)(h & 0xFFFF) / 65535.0f; } // 0–1

// a sprite from rows of '#' (and '.'), every pixel drawn sc × sc
static inline void drawSprite(Canvas& c, const char* const* rows, int n, int x, int y, int sc, Color col) {
	for (int r = 0; r < n; r++)
		for (int i = 0; rows[r][i]; i++)
			if (rows[r][i] == '#') c.fillRect(x + i * sc, y + r * sc, sc, sc, col);
}

// rainbow-ish colours for particles; on mono everything is white
static inline Color palette(const Canvas& c, uint32_t i) {
	static const Color p[] = {Color::rgb(255, 64, 64), Color::rgb(255, 196, 0), Color::rgb(64, 220, 96),
	                          Color::rgb(64, 160, 255), Color::rgb(200, 96, 255), Color::rgb(255, 255, 255)};
	return c.mono() ? kWhite : p[i % 6];
}

} // namespace kd

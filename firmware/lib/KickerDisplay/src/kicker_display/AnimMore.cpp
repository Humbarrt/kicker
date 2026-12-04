// More animation variants (spec 12 §4.3, 2026-12-04): slot machine, net, cracked glass,
// fireworks, trophy, rain, bowling, whistle, heartbeat, Zzz and the comeback. Text stays white on
// black; colours are for the effects (on mono everything is white).
#include <vector>

#include "AnimUtil.h"
#include "Display.h"
#include "Text.h"

namespace kd {

// --- sprites (16 wide; drawn sc × sc) ----------------------------------------------------------

static const char* const kTrophy[] = {
    "..############..", "##.##########.##", "#..##########..#", "#..##########..#", ".#.##########.#.",
    "..#.########.#..", "....########....", ".....######.....", "......####......", ".......##.......",
    ".......##.......", "......####......", ".....######.....", "....########....", "....########....",
};
static const char* const kCloud[] = {
    "....####........", "..########.###..", ".##############.", "################", "################",
    ".##############.",
};

// --- goal_for ----------------------------------------------------------------------------------

// slot machine: the own number spins like a reel through random numbers and stops on the new one
void Display::animGoalSlot(uint32_t t) {
	hideScore_ = true;
	drawBase(anim_.start + t);
	hideScore_ = false;
	ScoreLayout l = scoreLayout(score_, !look_.ownScoreOnly);
	// the other part stands still
	drawText(*d_, *l.f, l.colonX, l.base, l.colon, kWhite);
	drawText(*d_, *l.f, l.oppX, l.base, l.opp, kWhite);
	const int n = 14; // numbers on the reel; the last one is the new score
	float p = t < 1300 ? easeOut(span(t, 0, 1300)) : 1;
	float pos = p * (n - 1) * l.h;
	int i = (int)(pos / l.h);
	int off = (int)pos - i * l.h;
	auto entry = [&](int k) -> std::string {
		if (k >= n - 1) return l.own;
		if (k == 0) return std::to_string(anim_.from[0]); // it starts on the old number
		std::string s = l.own;
		for (size_t c = 0; c < s.size(); c++) s[c] = (char)('0' + hash(anim_.seed, k * 7 + (int)c) % 10);
		return s;
	};
	Canvas* screen = d_;
	View clip(*screen, 0, 0, l.ownX - 2, l.y, l.ownW + 4, l.h);
	drawText(clip, *l.f, l.ownX, l.base + off, entry(i), kWhite); // the reel turns downwards
	drawText(clip, *l.f, l.ownX, l.base + off - l.h, entry(i + 1), kWhite);
	// the reel's window: lines above and below, in the side's colour while it spins
	Color acc = d_->mono() ? kWhite : team_;
	if (t < 1500) {
		d_->fillRect(l.ownX - 3, l.y, l.ownW + 6, 1 + l.h / 40, acc);
		d_->fillRect(l.ownX - 3, l.y + l.h - 1 - l.h / 40, l.ownW + 6, 1 + l.h / 40, acc);
	}
	if (t > 1300 && t < 1800 && ((t - 1300) / 100) % 2 == 0) { // it stops: two flashes of the window
		d_->rect(l.ownX - 3, l.y, l.ownW + 6, l.h, acc);
	}
}

// a net: the ball flies in, the net bulges back and springs, then it fades over the score
void Display::animGoalNet(uint32_t t) {
	int w = d_->width(), h = d_->height();
	ScoreLayout l = scoreLayout(score_, !look_.ownScoreOnly);
	float cx = l.ownX + l.ownW / 2.0f, cy = l.base - l.f->ascent / 2.0f;
	Color net = d_->mono() ? kWhite : Color::rgb(200, 200, 210);
	int level = 16;
	if (t >= 1200) {
		drawBase(anim_.start + t);
		level = 16 - (int)(16 * span(t, 1200, 2000));
		if (level <= 0) return;
	}
	// the bulge: points are pulled towards the impact, a damped spring after it
	float amp = 0;
	if (t >= 450) {
		float s = (t - 450) / 1000.0f;
		amp = 0.8f * expf(-s * 4) * cosf(s * 18);
		if (amp < 0) amp *= 0.5f;
	}
	float R2 = (float)(w * w + h * h) / 14;
	auto pull = [&](float x, float y, int& ox, int& oy) {
		float dx = x - cx, dy = y - cy;
		float k = 1 - amp * expf(-(dx * dx + dy * dy) / R2);
		ox = (int)(cx + dx * k), oy = (int)(cy + dy * k);
	};
	auto seg = [&](float x0, float y0, float x1, float y1) {
		int ax, ay, bx, by;
		pull(x0, y0, ax, ay);
		pull(x1, y1, bx, by);
		// a line, dithered while it fades
		int dx = bx > ax ? bx - ax : ax - bx, sx = ax < bx ? 1 : -1;
		int dy = by > ay ? ay - by : by - ay, sy = ay < by ? 1 : -1;
		int err = dx + dy;
		for (;;) {
			if (bayer(ax, ay) < level) d_->set(ax, ay, net);
			if (ax == bx && ay == by) break;
			int e2 = 2 * err;
			if (e2 >= dy) err += dy, ax += sx;
			if (e2 <= dx) err += dx, ay += sy;
		}
	};
	int cell = h / 6 + 2;
	for (int x = -cell; x <= w + cell; x += cell)
		for (int y = -cell; y < h + cell; y += cell / 2) seg((float)x, (float)y, (float)x, (float)(y + cell / 2));
	for (int y = -cell; y <= h + cell; y += cell)
		for (int x = -cell; x < w + cell; x += cell / 2) seg((float)x, (float)y, (float)(x + cell / 2), (float)y);
	// the ball: from the bottom left into the net, smaller as it goes in
	if (t < 1200) {
		float p = span(t, 0, 450);
		float bx = -h / 5.0f + (cx + h / 5.0f) * easeOut(p);
		float by = h * 0.95f + (cy - h * 0.95f) * p;
		int r = (int)(h / 5.0f - p * h / 10.0f) + 1;
		if (t > 450) by += amp * h / 6;
		d_->disc((int)bx, (int)by, r, kWhite);
		d_->disc((int)bx - r / 4, (int)by - r / 4, r / 3, kBlack); // a patch, so it reads as a ball
		d_->disc((int)bx + r / 2, (int)by + r / 3, r / 5, kBlack);
	}
}

// --- goal_against ------------------------------------------------------------------------------

// jelly: the opponent's new number drops onto the score, which squashes and wobbles like jelly;
// two sweat drops fly off the own number
void Display::animGoalJelly(uint32_t t) {
	const uint32_t hit = 320;
	ScoreLayout old = scoreLayout(anim_.from, !look_.ownScoreOnly);
	ScoreLayout l = scoreLayout(score_, !look_.ownScoreOnly);
	hideScore_ = true;
	drawBase(anim_.start + t);
	hideScore_ = false;
	Canvas* screen = d_;
	if (t < hit) { // the drop: the new number falls into place (a ball, if only the own score shows)
		float p = span(t, 0, hit);
		int dy = (int)((1 - p * p) * -l.h);
		drawText(*d_, *old.f, old.ownX, old.base, old.own, kWhite);
		drawText(*d_, *old.f, old.colonX, old.base, old.colon, kWhite);
		View clip(*screen, 0, 0, l.x, l.y, l.w, l.h);
		if (look_.ownScoreOnly) {
			int r = l.h / 6 + 1;
			clip.disc(l.ownX + l.ownW / 2, l.y - r + (int)(p * p * (l.h / 2.0f)), r, kWhite);
		} else {
			drawText(clip, *l.f, l.oppX, l.base + dy, l.opp, kWhite);
			drawText(clip, *old.f, old.oppX, old.base + dy + l.h, old.opp, kWhite); // pushed out below
		}
		return;
	}
	// the squash: the whole score, scaled about the middle of its bottom
	float s = (t - hit) / 1000.0f;
	float sy = 1 - 0.38f * expf(-s * 5.5f) * cosf(s * 22);
	float sx = 1 / sqrtf(sy);
	drawScoreLayout(l, kWhite, kWhite);
	const Glyph* g0 = l.f->find('0');
	int bottom = g0 ? l.base - g0->top + g0->h : l.base;
	int cx = l.x + l.w / 2;
	std::vector<Color> px((size_t)l.w * l.h);
	for (int y = 0; y < l.h; y++)
		for (int x = 0; x < l.w; x++) px[(size_t)y * l.w + x] = d_->get(l.x + x, l.y + y);
	d_->fillRect(l.x, l.y, l.w, l.h, kBlack);
	for (int y = 0; y < l.h; y++)
		for (int x = 0; x < l.w; x++) {
			int fx = cx + (int)((l.x + x - cx) / sx), fy = bottom + (int)((l.y + y - bottom) / sy);
			if (fx < l.x || fy < l.y || fx >= l.x + l.w || fy >= l.y + l.h) continue;
			Color c = px[(size_t)(fy - l.y) * l.w + (fx - l.x)];
			if (c.r | c.g | c.b) d_->set(l.x + x, l.y + y, c);
		}
	if (t > 900 && t < 1600) { // sweat drops: up and away from the own number's top corners
		float q = span(t, 900, 1500);
		Color drop = d_->mono() ? kWhite : Color::rgb(120, 190, 255);
		int r = l.h / 18 + 1;
		int top = bottom - (g0 ? g0->h : l.f->ascent) - r;
		for (int side = -1; side <= 1; side += 2) {
			int x0 = l.ownX + l.ownW / 2 + side * l.ownW / 4; // from the top of the number, outwards
			int x = x0 + (int)(side * q * l.ownW * 0.35f);
			int y = top - (int)(q * l.h * 0.5f) + (int)(q * q * l.h * 0.6f);
			d_->disc(x, y, r, drop);
			for (int k = 1; k <= r; k++) d_->fillRect(x - (r - k) / 2, y - r - k, r - k + 1, 1, drop); // the tip
		}
	}
}

// --- golden_goal -------------------------------------------------------------------------------

// a heartbeat: an ECG line is written across the bottom, the frame beats on its peaks
void Display::animGoldenHeart(uint32_t t) {
	int w = d_->width(), h = d_->height();
	Color gold = d_->mono() ? kWhite : Color::rgb(255, 196, 0);
	Color line = d_->mono() ? kWhite : Color::rgb(255, 80, 80);
	int top = h / 2; // the ECG's band
	int mid = top + (h - top) / 2, amp = (h - top) / 2 - 2;
	int head = (int)(span(t, 0, 2100) * (w + 10)); // where the line is being written
	const int beats = 3;
	int period = w / beats;
	auto ecg = [&](int x) -> int { // the line's height at x: flat with a P-QRS-T spike per beat
		int k = (x + period / 2) % period;
		float u = (float)k / period;
		auto lerp = [](float a, float b, float x) { return a + (b - a) * x; };
		if (u > 0.30f && u < 0.38f) return (int)(-amp * 0.25f * sinf((u - 0.30f) / 0.08f * 3.1416f)); // P
		if (u >= 0.44f && u < 0.47f) return (int)(lerp(0, amp * 0.3f, (u - 0.44f) / 0.03f));          // Q
		if (u >= 0.47f && u < 0.52f) return (int)(lerp(amp * 0.3f, -amp, (u - 0.47f) / 0.05f));       // R up
		if (u >= 0.52f && u < 0.57f) return (int)(lerp(-amp, amp * 0.5f, (u - 0.52f) / 0.05f));       // R down
		if (u >= 0.57f && u < 0.60f) return (int)(lerp(amp * 0.5f, 0, (u - 0.57f) / 0.03f));          // S
		if (u > 0.68f && u < 0.80f) return (int)(-amp * 0.35f * sinf((u - 0.68f) / 0.12f * 3.1416f)); // T
		return 0;
	};
	int prev = mid;
	int thick = 1 + h / 100;
	for (int x = 0; x < w && x < head; x++) {
		int y = mid + ecg(x);
		for (int k = 0; k < thick; k++) d_->line(x - 1 < 0 ? 0 : x - 1, prev + k, x, y + k, line);
		prev = y;
	}
	if (head < w) d_->fillRect(head, mid + ecg(head) - 1, 3, 3, kWhite); // the writing dot
	// the frame beats when the head passes a peak
	int sinceBeat = (head + period / 2 - period * 52 / 100 + period) % period;
	float beat = sinceBeat < period / 6 ? 1 - (float)sinceBeat / (period / 6) : 0;
	int base = h / 30 + 1;
	int th = base + (int)(beat * base * 2);
	for (int i = 0; i < th; i++) d_->rect(i, i, w - 2 * i, h - 2 * i, gold);
	int m = base * 3 + 2;
	drawBigText(m, top - m, text("golden_goal"), kWhite);
	if (t > 2100) fadeTo((int)(16 * (1 - span(t, 2100, 2500))));
}

// --- win ---------------------------------------------------------------------------------------

// fireworks over the (dimmed) final score
void Display::animWinFireworks(uint32_t t) {
	int w = d_->width(), h = d_->height();
	drawBase(anim_.start + t);
	float dim = t < 2400 ? span(t, 0, 300) : 1 - span(t, 2400, 3000);
	fadeTo(16 - (int)(dim * 6));
	const int rockets = 5;
	int parts = 16 + w / 12;
	int sz = h / 36 + 1;
	// a fixed show: where each rocket goes up, how high it bursts (of w, h), when, its colour
	static const struct {
		float x, peak;
		uint16_t at;
		uint8_t col;
	} show[rockets] = {{0.25f, 0.28f, 100, 0}, {0.74f, 0.20f, 480, 1}, {0.50f, 0.36f, 860, 3}, {0.15f, 0.18f, 1240, 4},
	                   {0.84f, 0.32f, 1600, 2}};
	for (int r = 0; r < rockets; r++) {
		uint32_t at = show[r].at;
		if (t < at) continue;
		float s = (t - at) / 1000.0f;
		float x = w * show[r].x;
		float peak = h * show[r].peak;
		Color c = palette(*d_, show[r].col);
		if (s < 0.45f) { // rising, with a short trail
			float y = h - (h - peak) * easeOut(s / 0.45f);
			d_->fillRect((int)x, (int)y, sz, sz * 3, kWhite);
			continue;
		}
		float b = s - 0.45f; // bursting
		if (b > 1.3f) continue;
		int level = 16 - (int)(16 * clamp01((b - 0.6f) / 0.7f));
		float speed = h * (0.55f + 0.08f * (r % 3));
		for (int i = 0; i < parts; i++) {
			float a = i * 6.2832f / parts;
			float px = x + cosf(a) * speed * b;
			float py = peak + sinf(a) * speed * b + h * 0.6f * b * b; // gravity
			if (bayer((int)px, (int)py) < level) d_->fillRect((int)px, (int)py, sz, sz, i % 3 ? c : kWhite);
		}
	}
}

// a trophy rises, a shine sweeps over it, stars twinkle
void Display::animWinTrophy(uint32_t t) {
	int w = d_->width(), h = d_->height();
	if (t >= 2400) {
		drawBase(anim_.start + t);
		fadeTo((int)(16 * span(t, 2400, 3000)));
		return;
	}
	Color gold = d_->mono() ? kWhite : Color::rgb(255, 196, 0);
	int sc = h * 3 / 4 / 15;
	if (sc < 1) sc = 1;
	int tw = 16 * sc, th = 15 * sc;
	int x = (w - tw) / 2;
	int y = h + (int)((((h - th) / 2) - h) * easeOut(span(t, 0, 800)));
	drawSprite(*d_, kTrophy, 15, x, y, sc, gold);
	if (t > 900 && t < 1500) { // the shine: a diagonal band over the cup
		int band = (int)(span(t, 900, 1500) * (tw + th)) - th;
		for (int yy = 0; yy < th; yy++)
			for (int k = 0; k < sc * 2; k++) {
				int xx = band + (th - yy) / 2 + k;
				if (xx < 0 || xx >= tw) continue;
				Color c = d_->get(x + xx, y + yy);
				if (c.r | c.g | c.b) d_->set(x + xx, y + yy, d_->mono() ? kBlack : kWhite);
			}
	}
	if (t > 1200) { // stars around it, blinking one after another
		for (int i = 0; i < 6; i++) {
			if (((t / 160) + i) % 3 == 0) continue;
			// fixed spots around the cup (in cup pixels from its top left), three on each side
			static const int spot[6][2] = {{-3, 1}, {19, 3}, {-5, 8}, {21, 10}, {-2, 13}, {18, 14}};
			int sx = x + spot[i][0] * sc, sy = y + spot[i][1] * sc;
			int r = sc + 1;
			d_->fillRect(sx - r, sy, 2 * r + 1, 1 + sc / 2, kWhite);
			d_->fillRect(sx, sy - r, 1 + sc / 2, 2 * r + 1, kWhite);
		}
	}
}

// --- lose --------------------------------------------------------------------------------------

// a small cloud drifts over the own score and rains on it
void Display::animLoseRain(uint32_t t) {
	int w = d_->width(), h = d_->height();
	drawBase(anim_.start + t);
	ScoreLayout l = scoreLayout(score_, !look_.ownScoreOnly);
	int sc = l.ownW / 14 + 1;
	int cw = 16 * sc, chh = 6 * sc;
	int cx = l.ownX + l.ownW / 2 - cw / 2;
	int cy = l.y - chh / 2;
	if (cy < 0) cy = 0;
	float in = easeOut(span(t, 0, 500)), out = easeIn(span(t, 1900, 2400));
	int x = -cw + (int)((cx + cw) * in) + (int)(out * (w - cx + cw));
	Color rain = d_->mono() ? kWhite : Color::rgb(90, 160, 255);
	Color cloud = d_->mono() ? kWhite : Color::rgb(170, 170, 180);
	// the score gets wet: it dims while it rains
	float wet = t < 1900 ? span(t, 500, 1200) : 1 - span(t, 1900, 2400);
	fadeRect(l.ownX - 2, l.y, l.ownW + 4, l.h, 16 - (int)(wet * 6));
	if (t > 450 && t < 2100) { // drops
		int drops = 14;
		for (int i = 0; i < drops; i++) {
			// evenly under the cloud; neighbours fall out of step (every 5th lane, so no rows)
			int dx = x + sc + ((i * 5) % drops) * (cw - 3 * sc) / (drops - 1);
			int fallH = h - (cy + chh);
			int phase = (int)(t + i * 400 / drops) % 400;
			int dy = cy + chh + phase * fallH / 400;
			d_->fillRect(dx, dy, sc, sc * 3, rain);
		}
	}
	drawSprite(*d_, kCloud, 6, x, cy, sc, cloud);
}

// --- shutout_win -------------------------------------------------------------------------------

// bowling: a ball rolls in and knocks the 0 away, spinning
void Display::animShutoutBowl(uint32_t t) {
	ScoreLayout l = scoreLayout(score_, true);
	int w = d_->width(), h = d_->height();
	if (t >= 2100) {
		drawBase(anim_.start + t);
		fadeTo((int)(16 * span(t, 2100, 2600)));
		return;
	}
	int bx, by, bw, bh;
	scoreBox(bx, by, bw, bh);
	drawBase(anim_.start + t);
	d_->fillRect(bx, by, bw, bh, kBlack);
	drawScoreLayout(l, kWhite, kWhite);
	const Glyph* g0 = l.f->find('0');
	int zx = l.oppX, zw = l.oppW;
	int zy = g0 ? l.base - g0->top : l.base - l.f->ascent, zh = g0 ? g0->h : l.f->ascent;
	int r = zh / 4 + 1;
	int groundY = zy + zh - r; // the ball rolls along the 0's bottom
	const uint32_t hit = 600;
	float bxp = t < hit ? -r + (zx - r + r) * easeIn(span(t, 0, hit)) : zx + (w - zx + 2 * r) * span(t, hit, hit + 500);
	Color ball = d_->mono() ? kWhite : (team_.light() ? team_ : Color::rgb(64, 160, 255));
	if (t >= hit) { // the 0 flies off up and to the right, turning
		std::vector<uint8_t> px((size_t)zw * zh);
		for (int y = 0; y < zh; y++)
			for (int x = 0; x < zw; x++) {
				Color p = d_->get(zx + x, zy + y);
				px[(size_t)y * zw + x] = (p.r | p.g | p.b) != 0;
			}
		d_->fillRect(zx, zy, zw, zh, kBlack);
		float s = (t - hit) / 1000.0f;
		float ang = s * 9;
		float ca = cosf(ang), sa = sinf(ang);
		float ox = zx + zw / 2.0f + s * w * 0.5f, oy = zy + zh / 2.0f - s * h * 1.2f + h * 1.6f * s * s;
		for (int y = 0; y < zh; y++)
			for (int x = 0; x < zw; x++) {
				if (!px[(size_t)y * zw + x]) continue;
				float dx = x - zw / 2.0f, dy = y - zh / 2.0f;
				d_->fillRect((int)(ox + dx * ca - dy * sa), (int)(oy + dx * sa + dy * ca), 2, 2, kWhite);
			}
	}
	d_->disc((int)bxp, groundY, r, ball);
	float roll = bxp / (r > 0 ? r : 1); // the finger holes turn as it rolls
	for (int i = 0; i < 3; i++) {
		float a = roll + i * 0.5f;
		int hx = (int)bxp + (int)(cosf(a) * r * 0.5f), hy = groundY + (int)(sinf(a) * r * 0.5f);
		d_->disc(hx, hy, r / 7 + 1, kBlack);
	}
}

// --- kickoff -----------------------------------------------------------------------------------

// a whistle blows: sound rings pulse out of it, then the score fades in under the last ring
void Display::animKickoffWhistle(uint32_t t) {
	int w = d_->width(), h = d_->height();
	int cx = w / 2, cy = h / 2;
	if (t > 700) drawBase(anim_.start + t);
	if (t > 700) fadeTo((int)(16 * span(t, 700, 1200)));
	Color c = d_->mono() ? kWhite : team_;
	for (int i = 0; i < 4; i++) { // rings, one every 150 ms
		int at = i * 150;
		if ((int)t < at) continue;
		float p = span(t, at, at + 700);
		if (p >= 1) continue;
		int r = h / 6 + (int)(p * (w + h) / 2);
		int level = 16 - (int)(p * 16);
		for (int a = 0; a < 360; a += 2) { // a dithered ring, fading as it grows
			float rad = a * 3.1416f / 180;
			int x = cx + (int)(cosf(rad) * r), y = cy + (int)(sinf(rad) * r);
			if (bayer(x, y) < level) d_->fillRect(x, y, 1 + h / 60, 1 + h / 60, c);
		}
	}
	if (t < 800) { // the whistle: a round body with a mouthpiece
		int r = h / 7 + 1;
		int shake = (int)(sinf(t * 0.12f) * (1 + h / 80));
		d_->disc(cx - r / 2 + shake, cy, r, kWhite);
		d_->fillRect(cx - r / 2 + shake, cy - r, r * 2, r * 2 / 3, kWhite);
		d_->disc(cx - r / 2 + shake, cy, r / 3, kBlack);
	}
}

// --- sleep -------------------------------------------------------------------------------------

// Zzz: the layout fades while z's float up and away
void Display::animSleepZzz(uint32_t t) {
	int w = d_->width(), h = d_->height();
	drawBase(anim_.start + t);
	fadeTo(16 - (int)(16 * span(t, 0, 700)));
	for (int i = 0; i < 3; i++) {
		int at = i * 250;
		if ((int)t < at) continue;
		float p = span(t, at, at + 900);
		if (p >= 1) continue;
		int want = h / 6 + i * h / 8; // each z bigger than the last
		const Font& f = textFont(want < 32 ? want : 32, look_.smooth);
		int sc = want / f.lineHeight < 1 ? 1 : want / f.lineHeight;
		int x = w / 2 + (int)(p * w / 4) + i * w / 12;
		int y = h * 3 / 4 - (int)(p * h * 0.7f);
		drawText(*d_, f, x, y, "z", kWhite, sc);
		fadeRect(x, y - f.ascent * sc, f.lineHeight * sc, f.lineHeight * sc, 16 - (int)(16 * clamp01((p - 0.6f) / 0.4f)));
	}
}

// --- comeback ----------------------------------------------------------------------------------

// speed lines whizz past, the word shoots in, then the levelling score flips in
void Display::animComeback(uint32_t t) {
	int w = d_->width(), h = d_->height();
	if (t >= 1600) { // the new score
		drawBase(anim_.start + t);
		fadeTo((int)(16 * span(t, 1600, 2000)));
		return;
	}
	Color c = d_->mono() ? kWhite : team_;
	for (int i = 0; i < 12; i++) { // speed lines from the right to the left
		// twelve lanes, evenly down the screen; lengths and starts staggered, not random
		int y = (2 * i + 1) * h / 24 + ((i % 3) - 1) * h / 60;
		int len = w / 6 + ((i * 7) % 12) * w / 36;
		int speed = w * 3;
		int x = w - (int)(((t + ((i * 5) % 12) * 60) * speed / 1000) % (w + len));
		d_->fillRect(x, y, len, 1 + h / 80, i % 3 ? c : kWhite);
	}
	// the word: shoots in from the right, overshoots a little, then stands
	BigText b = bigText(text("comeback"), w - 4, h / 2, look_.smooth);
	float p = span(t, 100, 600);
	float e = p < 1 ? 1 - (1 - p) * (1 - p) * cosf(p * 4) : 1;
	int lh = b.f->lineHeight * b.scale;
	int top = (h - b.height()) / 2;
	d_->fillRect(0, top - 2, w, b.height() + 4, kBlack);
	for (int i = 0; i < b.lines; i++) {
		int lw = textWidth(*b.f, b.line[i]) * b.scale;
		int x = (w - lw) / 2 + (int)((1 - e) * w);
		drawText(*d_, *b.f, x, top + i * lh + b.f->ascent * b.scale, b.line[i], kWhite, b.scale);
	}
}

} // namespace kd

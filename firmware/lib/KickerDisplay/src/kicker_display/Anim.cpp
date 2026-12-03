// The animations (spec 12 §4.3): each is a function of the time since it started that draws over
// or instead of the layout. Bold and short; written against colour roles, so they work in mono
// (white on black) and in colour (the side colour as the accent). Randomness comes from the
// animation's seed, so a frame is the same every time it is drawn (snapshot tests, the lab).
#include <math.h>

#include "Display.h"
#include "Text.h"

namespace kd {

static const Color kBlack = Color::rgb(0, 0, 0);
static const Color kWhite = Color::rgb(255, 255, 255);

// name, variants, length of each variant in ms
struct AnimInfo {
	const char* name;
	int variants;
	uint32_t ms[2];
};
static const AnimInfo kInfo[] = {
    {"goal_for", 2, {2200, 1600}}, {"goal_against", 1, {1500}}, {"golden_goal", 1, {2500}},
    {"win", 1, {3000}},           {"lose", 1, {2000}},          {"draw", 1, {2000}},
    {"shutout_win", 1, {3000}},   {"shutout_lose", 1, {3000}},  {"kickoff", 1, {1200}},
    {"wake", 1, {800}},           {"sleep", 1, {800}},
};
const int Display::kAnimCount = sizeof kInfo / sizeof kInfo[0];
const char* const Display::kAnims[] = {"goal_for", "goal_against", "golden_goal", "win",  "lose", "draw",
                                       "shutout_win", "shutout_lose", "kickoff", "wake", "sleep"};

static const AnimInfo* info(const std::string& name) {
	for (const AnimInfo& a : kInfo)
		if (name == a.name) return &a;
	return nullptr;
}

int Display::variants(const std::string& name) {
	const AnimInfo* a = info(name);
	return a ? a->variants : 0;
}

uint32_t Display::duration(const std::string& name, int variant) {
	const AnimInfo* a = info(name);
	if (!a || variant < 0 || variant >= a->variants) return 0;
	return a->ms[variant];
}

uint32_t Display::random() { // xorshift32
	rng_ ^= rng_ << 13;
	rng_ ^= rng_ >> 17;
	rng_ ^= rng_ << 5;
	return rng_;
}

bool Display::anim(const std::string& name, uint32_t now) {
	int n = variants(name);
	if (n == 0) return false;
	int v = (int)(random() % n);
	auto last = lastVariant_.find(name);
	if (n > 1 && last != lastVariant_.end() && last->second == v) v = (v + 1 + (int)(random() % (n - 1))) % n;
	return anim(name, now, v);
}

bool Display::anim(const std::string& name, uint32_t now, int variant) {
	uint32_t dur = duration(name, variant);
	if (dur == 0) return false;
	anim_.name = name;
	anim_.variant = variant;
	anim_.start = now;
	anim_.dur = dur;
	anim_.seed = random();
	// the score before: the server sends the animation first, then the new state – but if the
	// state came just before, the score before that
	bool justChanged = now - scoreAt_ < 500 && scoreAt_ != 0;
	anim_.from[0] = justChanged ? prevScore_[0] : score_[0];
	anim_.from[1] = justChanged ? prevScore_[1] : score_[1];
	lastVariant_[name] = variant;
	return true;
}

bool Display::animating(uint32_t now) const { return anim_.dur > 0 && now - anim_.start < anim_.dur; }

// --- helpers ----------------------------------------------------------------------------------

static float clamp01(float x) { return x < 0 ? 0 : x > 1 ? 1 : x; }
static float easeOut(float x) { return 1 - (1 - x) * (1 - x) * (1 - x); }
static float easeIn(float x) { return x * x * x; }
// 0 → 1 between ms a and b
static float span(uint32_t t, uint32_t a, uint32_t b) { return clamp01((float)((int)t - (int)a) / (float)(b - a)); }

// a small hash: the same particle gets the same numbers in every frame
static uint32_t hash(uint32_t a, uint32_t b) {
	uint32_t h = a * 0x9E3779B1u ^ (b + 0x7F4A7C15u + (a << 6) + (a >> 2));
	h ^= h >> 15;
	h *= 0x2C1B3C6Du;
	h ^= h >> 12;
	return h;
}
static float unit(uint32_t h) { return (float)(h & 0xFFFF) / 65535.0f; } // 0–1

void Display::fadeTo(int level) {
	if (level >= 16) return;
	for (int y = 0; y < d_->height(); y++)
		for (int x = 0; x < d_->width(); x++)
			if (bayer(x, y) >= level) d_->set(x, y, kBlack);
}

void Display::drawAnim(uint32_t now) {
	uint32_t t = now - anim_.start;
	const std::string& n = anim_.name;
	if (n == "goal_for")
		anim_.variant == 1 ? animGoalFlip(t) : animGoalBurst(t);
	else if (n == "goal_against")
		animGoalAgainst(t);
	else if (n == "golden_goal")
		animGoldenGoal(t);
	else if (n == "win")
		animWin(t);
	else if (n == "lose")
		animLose(t);
	else if (n == "draw")
		animDraw(t);
	else if (n == "shutout_win" || n == "shutout_lose")
		animShutout(t, n == "shutout_win");
	else if (n == "kickoff")
		animKickoff(t);
	else if (n == "wake" || n == "sleep")
		animWake(t, n == "wake");
}

// --- goal_for ---------------------------------------------------------------------------------

// burst: a flash, rings out of the own score, the new score blinking
void Display::animGoalBurst(uint32_t t) {
	Color acc = d_->mono() ? kWhite : team_;
	if (t < 120) { // flash
		d_->clear(acc);
		return;
	}
	drawBase(anim_.start + t);
	ScoreLayout l = scoreLayout(shown_, !look_.ownScoreOnly);
	int cx = l.ownX + l.ownW / 2, cy = l.base - l.f->ascent / 2;
	int maxR = d_->width() + d_->height();
	int thick = d_->height() / 16 + 1;
	for (int i = 0; i < 3; i++) { // three rings, one after another
		float p = span(t, 120 + i * 150, 1000 + i * 150);
		if (p <= 0 || p >= 1) continue;
		int r = (int)(easeOut(p) * maxR);
		d_->circle(cx, cy, r, acc, thick);
	}
	if (t > 1000 && t < 1800 && ((t - 1000) / 133) % 2 == 0) // the new own score blinks
		d_->invert(l.ownX - 2, l.y, l.ownW + 4, l.h);
}

// flip: the own score rolls from the old number to the new one, then sparks
void Display::animGoalFlip(uint32_t t) {
	shown_ = score_;
	drawBase(anim_.start + t);
	ScoreLayout now = scoreLayout(score_, !look_.ownScoreOnly);
	ScoreLayout old = scoreLayout(anim_.from, !look_.ownScoreOnly);
	Color col = d_->mono() ? kWhite : team_;
	// the own part rolls inside the score box
	int x0 = now.ownX < old.ownX ? now.ownX : old.ownX;
	int x1 = now.ownX + now.ownW > old.ownX + old.ownW ? now.ownX + now.ownW : old.ownX + old.ownW;
	d_->fillRect(x0, now.y, x1 - x0, now.h, kBlack);
	float p = span(t, 150, 750);
	float e = p < 1 ? easeOut(p) : 1;
	int off = (int)(e * now.h);
	Canvas* screen = d_;
	View clip(*screen, 0, 0, 0, now.y, screen->width(), now.h);
	drawText(clip, *old.f, old.ownX, old.base - off, old.own, col);
	drawText(clip, *now.f, now.ownX, now.base + now.h - off, now.own, col);
	if (t > 750) { // sparks around the new number
		float q = span(t, 750, 1600);
		int cx = now.ownX + now.ownW / 2, cy = now.base - now.f->ascent / 2;
		for (int i = 0; i < 14; i++) {
			float a = unit(hash(anim_.seed, i)) * 6.2832f;
			float dist = (now.f->ascent * 0.6f + 2) + easeOut(q) * now.h * (0.6f + unit(hash(i, anim_.seed)));
			int x = cx + (int)(cosf(a) * dist), y = cy + (int)(sinf(a) * dist * 0.8f);
			if (q < 0.85f || i % 2) d_->fillRect(x, y, 2, 2, col);
		}
	}
}

// --- goal_against -----------------------------------------------------------------------------

// the screen shakes, then the opponent's number rolls in, dimmed
void Display::animGoalAgainst(uint32_t t) {
	Canvas* screen = d_;
	float shake = 1 - span(t, 0, 500);
	int amp = d_->width() / 24 + 1;
	int dx = (int)(sinf(t * 0.06f) * amp * shake);
	View v(*screen, dx, 0);
	d_ = &v;
	shown_ = t < 500 ? anim_.from : score_;
	drawBase(anim_.start + t);
	d_ = screen;
	if (t < 500 && ((t / 80) % 2 == 0)) { // a dimmed flash
		for (int y = 0; y < d_->height(); y++)
			for (int x = (y & 1); x < d_->width(); x += 2) d_->set(x, y, kWhite);
		return;
	}
	if (look_.ownScoreOnly || t < 500) return;
	ScoreLayout now = scoreLayout(score_, true);
	ScoreLayout old = scoreLayout(anim_.from, true);
	float p = span(t, 500, 1000);
	if (p >= 1) return;
	int off = (int)(easeOut(p) * now.h);
	d_->fillRect(now.oppX - 2, now.y, d_->width() - now.oppX + 2, now.h, kBlack);
	Color dim = d_->mono() ? kWhite : opp_;
	View clip(*screen, 0, 0, 0, now.y, screen->width(), now.h);
	drawText(clip, *old.f, old.oppX, old.base + off, old.opp, dim); // falls out downwards
	drawText(clip, *now.f, now.oppX, now.base - now.h + off, now.opp, dim);
}

// --- golden_goal ------------------------------------------------------------------------------

// a pulsing frame and the words, inverted every 300 ms
void Display::animGoldenGoal(uint32_t t) {
	Color acc = d_->mono() ? kWhite : Color::rgb(255, 196, 0);
	int w = d_->width(), h = d_->height();
	bool inv = (t / 300) % 2 == 1 && t < 2100;
	if (inv) d_->clear(acc);
	int th = 1 + (int)((1 + sinf(t * 0.02f)) * (h / 20 + 1));
	if (!inv)
		for (int i = 0; i < th; i++) d_->rect(i, i, w - 2 * i, h - 2 * i, acc);
	int m = th + 2;
	drawBigText(m, h - 2 * m, text("golden_goal"), inv ? kBlack : acc);
	if (t > 2100) fadeTo((int)(16 * (1 - span(t, 2100, 2500))));
}

// --- win, lose, draw --------------------------------------------------------------------------

// confetti over the final score
void Display::animWin(uint32_t t) {
	if (t < 150) {
		d_->clear(d_->mono() ? kWhite : team_);
		return;
	}
	drawBase(anim_.start + t);
	int w = d_->width(), h = d_->height();
	int n = 12 + w * h / 400;
	if (n > 120) n = 120;
	int sz = h / 32 + 1;
	float secs = (t - 150) / 1000.0f;
	for (int i = 0; i < n; i++) {
		uint32_t r = hash(anim_.seed, i);
		float x0 = unit(r) * w;
		float delay = unit(r >> 8) * 0.8f;
		float speed = (0.35f + unit(hash(r, 1)) * 0.5f) * h;
		float s = secs - delay;
		if (s < 0) continue;
		float y = -sz + s * speed;
		if (y > h) continue;
		float x = x0 + sinf(s * 6 + i) * (w / 40.0f + 1);
		Color c = kWhite;
		if (!d_->mono()) c = i % 3 == 0 ? team_ : i % 3 == 1 ? kWhite : Color::rgb(255, 196, 0);
		bool flat = ((int)(s * 8 + i) % 2) == 0; // turning: wide, then narrow
		d_->fillRect((int)x, (int)y, flat ? sz + 1 : sz > 1 ? sz - 1 : 1, flat ? sz : sz + 1, c);
	}
}

// the layout sinks and dims, then comes back
void Display::animLose(uint32_t t) {
	Canvas* screen = d_;
	float down = t < 1200 ? easeOut(span(t, 0, 900)) : 1 - easeIn(span(t, 1300, 2000));
	int dy = (int)(down * d_->height() / 6);
	View v(*screen, 0, dy);
	d_ = &v;
	drawBase(anim_.start + t);
	d_ = screen;
	fadeTo(16 - (int)(down * 9));
}

// two halves close in, the word, and they open again on the score
void Display::animDraw(uint32_t t) {
	int w = d_->width(), h = d_->height();
	float close = t < 1000 ? easeOut(span(t, 0, 500)) : 1 - easeIn(span(t, 1400, 2000));
	if (close < 1) drawBase(anim_.start + t);
	int half = (int)(close * (w / 2 + 1));
	Color c = d_->mono() ? kWhite : team_;
	Color o = d_->mono() ? kWhite : opp_;
	d_->fillRect(0, 0, half, h, c);
	d_->fillRect(w - half, 0, half, h, o);
	if (close >= 1) drawBigText(h / 6, h - h / 3, text("draw"), kBlack);
}

// --- shutout ----------------------------------------------------------------------------------

// "the destruction": the 0 cracks and falls apart (the opponent's when this side won, the own
// one when it lost)
void Display::animShutout(uint32_t t, bool win) {
	ScoreLayout l = scoreLayout(score_, true);
	Color own = d_->mono() ? kWhite : team_;
	Color opp = d_->mono() ? kWhite : opp_;
	if (t >= 2600) { // the score without the 0 comes back
		drawBase(anim_.start + t);
		fadeTo((int)(16 * span(t, 2600, 3000)));
		return;
	}
	// the band lines of the layout, then the score with both numbers
	int bx, by, bw, bh;
	scoreBox(bx, by, bw, bh);
	drawBase(anim_.start + t);
	d_->fillRect(bx, by, bw, bh, kBlack);
	drawScoreLayout(l, own, opp);
	int zx = win ? l.oppX : l.ownX, zw = win ? l.oppW : l.ownW;
	int zy = l.base - l.f->ascent, zh = l.f->ascent;
	Color zc = win ? opp : own;
	if (t < 700) { // the crack grows through the 0, the 0 shivers a little
		float p = span(t, 100, 700);
		int segs = 6;
		int px = zx + zw / 2, py = zy - 1;
		for (int i = 0; i < segs && i < (int)(p * segs) + 1; i++) {
			int nx = zx + zw / 2 + ((i % 2) ? zw / 4 : -zw / 4) + (int)(unit(hash(anim_.seed, i)) * 3) - 1;
			int ny = zy + (i + 1) * (zh + 2) / segs;
			d_->line(px, py, nx, ny, kBlack);
			d_->line(px + 1, py, nx + 1, ny, kBlack);
			px = nx, py = ny;
		}
		return;
	}
	// the 0 falls apart: blocks of its pixels fly off and fall
	int blk = zh / 10 + 2;
	float s = (t - 700) / 1000.0f;
	float g = d_->height() * 2.2f;
	std::vector<uint8_t> px((size_t)zw * zh);
	for (int y = 0; y < zh; y++)
		for (int x = 0; x < zw; x++) { Color p = d_->get(zx + x, zy + y); px[(size_t)y * zw + x] = (p.r | p.g | p.b) != 0; } // the 0's pixels
	d_->fillRect(zx, zy, zw, zh, kBlack);
	for (int by0 = 0; by0 < zh; by0 += blk)
		for (int bx0 = 0; bx0 < zw; bx0 += blk) {
			uint32_t r = hash(anim_.seed, (uint32_t)(by0 * 997 + bx0));
			float vx = (unit(r) - 0.5f) * d_->width() * 0.6f + ((bx0 - zw / 2) * 2.0f);
			float vy = -unit(r >> 8) * d_->height() * 0.8f;
			int ox = (int)(vx * s), oy = (int)(vy * s + g * s * s / 2);
			for (int y = by0; y < by0 + blk && y < zh; y++)
				for (int x = bx0; x < bx0 + blk && x < zw; x++)
					if (px[(size_t)y * zw + x]) d_->set(zx + x + ox, zy + y + oy, zc);
		}
}

// --- kickoff, wake, sleep ---------------------------------------------------------------------

// a ball bounces in to the middle and opens into a ring that uncovers the score
void Display::animKickoff(uint32_t t) {
	int w = d_->width(), h = d_->height();
	int r = h / 8 + 2;
	int cx = w / 2, cy = h / 2;
	Color c = d_->mono() ? kWhite : team_;
	if (t < 500) {
		float p = span(t, 0, 500);
		int x = (int)(-r + easeOut(p) * (cx + r));
		float b = fabsf(cosf(p * 3.1416f * 1.5f)) * (1 - p);
		int y = cy - (int)(b * h / 3);
		d_->disc(x, y, r, c);
		d_->disc(x - r / 3, y - r / 3, r / 3, kBlack); // a patch on the ball
		return;
	}
	float p = easeOut(span(t, 500, 1200));
	int R = r + (int)(p * (w + h) / 2);
	drawBase(anim_.start + t);
	// outside the ring stays dark
	long R2 = (long)R * R;
	for (int y = 0; y < h; y++)
		for (int x = 0; x < w; x++)
			if ((long)(x - cx) * (x - cx) + (long)(y - cy) * (y - cy) > R2) d_->set(x, y, kBlack);
	d_->circle(cx, cy, R, c, h / 20 + 1);
}

// wake: a line opens to the screen and it fades in; sleep: the other way round (an old TV)
void Display::animWake(uint32_t t, bool wake) {
	int w = d_->width(), h = d_->height();
	float p = span(t, 0, anim_.dur);
	if (!wake) p = 1 - p;
	if (p < 0.35f) { // a line that grows from the middle
		float q = p / 0.35f;
		int lw = (int)(q * w);
		d_->fillRect((w - lw) / 2, h / 2 - 1, lw, 2, kWhite);
		return;
	}
	float q = (p - 0.35f) / 0.65f;
	int lh = (int)(easeOut(q) * h);
	drawBase(anim_.start + t);
	fadeTo((int)(q * 16));
	int top = (h - lh) / 2;
	d_->fillRect(0, 0, w, top, kBlack);
	d_->fillRect(0, top + lh, w, h - top - lh, kBlack);
}

} // namespace kd

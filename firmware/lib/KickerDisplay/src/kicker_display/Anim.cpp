// The animations (spec 12 §4.3): each is a function of the time since it started that draws over
// or instead of the layout. Bold and short; written against colour roles, so they work in mono
// (white on black) and in colour (the side colour as the accent). Randomness comes from the
// animation's seed, so a frame is the same every time it is drawn (snapshot tests, the lab).
#include <math.h>

#include "Display.h"
#include "AnimUtil.h"
#include "Text.h"

namespace kd {


// name, variants, length of each variant in ms
struct AnimInfo {
	const char* name;
	int variants;
	uint32_t ms[4];
};
// the variants of a name, in the order of the drawing functions in drawAnim
static const AnimInfo kInfo[] = {
    {"goal_for", 4, {2200, 1600, 1800, 2000}}, // burst, flip, slot machine, net
    {"goal_against", 2, {1500, 1700}},         // shake, jelly
    {"golden_goal", 2, {2500, 2500}},          // pulse, heartbeat
    {"win", 3, {3000, 3000, 3000}},            // confetti, fireworks, trophy
    {"lose", 2, {2000, 2400}},                 // sink, rain
    {"draw", 2, {2400, 3200}},                 // rainbow, dove
    {"shutout_win", 2, {3000, 2600}},          // shatter, bowling
    {"shutout_lose", 1, {3000}},               // shatter
    {"kickoff", 2, {1200, 1200}},              // ball, whistle
    {"wake", 1, {800}},                        // old TV
    {"sleep", 2, {800, 1400}},                 // old TV, Zzz
    {"comeback", 1, {2000}},                   // speed lines
};
const int Display::kAnimCount = sizeof kInfo / sizeof kInfo[0];
const char* const Display::kAnims[] = {"goal_for",     "goal_against", "golden_goal", "win",  "lose",  "draw",
                                       "shutout_win",  "shutout_lose", "kickoff",     "wake", "sleep", "comeback"};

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
	// one fixed seed: the particles that are still drawn from it (confetti, the shatter's pieces,
	// the slot machine's numbers) look the same every time – checked once, not left to chance
	anim_.seed = kSeed;
	// the score before: the server sends the animation first, then the new state – but if the
	// state came just before, the score before that
	bool justChanged = now - scoreAt_ < 500 && scoreAt_ != 0;
	anim_.from[0] = justChanged ? prevScore_[0] : score_[0];
	anim_.from[1] = justChanged ? prevScore_[1] : score_[1];
	lastVariant_[name] = variant;
	return true;
}

bool Display::animPick(const std::string& name, uint32_t now, uint32_t pick) {
	int n = variants(name);
	if (n == 0) return false;
	int v = (int)(hash(pick, 0x51C) % (uint32_t)n);
	auto last = lastPicked_.find(name);
	if (n > 1 && last != lastPicked_.end() && last->second == v) v = (v + 1) % n; // not twice in a row
	lastPicked_[name] = v;
	if (anim_.name == name && animating(now) && now - anim_.start < 1000) { // already playing it
		anim_.variant = v;
		anim_.dur = duration(name, v);
		lastVariant_[name] = v;
		return true;
	}
	return anim(name, now, v);
}

bool Display::animating(uint32_t now) const { return anim_.dur > 0 && now - anim_.start < anim_.dur; }

// --- helpers ----------------------------------------------------------------------------------


void Display::fadeTo(int level) { fadeRect(0, 0, d_->width(), d_->height(), level); }

void Display::fadeRect(int x0, int y0, int w, int h, int level) {
	if (level >= 16) return;
	for (int y = y0; y < y0 + h; y++)
		for (int x = x0; x < x0 + w; x++)
			if (bayer(x, y) >= level) d_->set(x, y, kBlack);
}

void Display::drawAnim(uint32_t now) {
	uint32_t t = now - anim_.start;
	const std::string& n = anim_.name;
	int v = anim_.variant;
	if (n == "goal_for")
		v == 3 ? animGoalNet(t) : v == 2 ? animGoalSlot(t) : v == 1 ? animGoalFlip(t) : animGoalBurst(t);
	else if (n == "goal_against")
		v == 1 ? animGoalJelly(t) : animGoalAgainst(t);
	else if (n == "golden_goal")
		v == 1 ? animGoldenHeart(t) : animGoldenGoal(t);
	else if (n == "win")
		v == 2 ? animWinTrophy(t) : v == 1 ? animWinFireworks(t) : animWin(t);
	else if (n == "lose")
		v == 1 ? animLoseRain(t) : animLose(t);
	else if (n == "comeback")
		animComeback(t);
	else if (n == "draw")
		anim_.variant == 1 ? animDrawDove(t) : animDrawRainbow(t);
	else if (n == "shutout_win" && v == 1)
		animShutoutBowl(t);
	else if (n == "shutout_win" || n == "shutout_lose")
		animShutout(t, n == "shutout_win");
	else if (n == "kickoff")
		v == 1 ? animKickoffWhistle(t) : animKickoff(t);
	else if (n == "sleep" && v == 1)
		animSleepZzz(t);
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
		d_->fillRect(l.ownX - 1, l.y, l.ownW + 2, l.h, kBlack);
}

// flip: the own score rolls from the old number to the new one, then sparks
void Display::animGoalFlip(uint32_t t) {
	shown_ = score_;
	drawBase(anim_.start + t);
	ScoreLayout now = scoreLayout(score_, !look_.ownScoreOnly);
	ScoreLayout old = scoreLayout(anim_.from, !look_.ownScoreOnly);
	Color col = kWhite; // text is always white; colours are for the effects
	Color spark = d_->mono() ? kWhite : team_;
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
			float a = 0.2f + i * 6.2832f / 14; // evenly round, three distances
			float dist = (now.f->ascent * 0.6f + 2) + easeOut(q) * now.h * (0.6f + 0.25f * (i % 3));
			int x = cx + (int)(cosf(a) * dist), y = cy + (int)(sinf(a) * dist * 0.8f);
			int sz = now.h / 24 + 2;
			if (q < 0.85f || i % 2) d_->fillRect(x, y, sz, sz, spark);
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
	Color dim = kWhite;
	View clip(*screen, 0, 0, 0, now.y, screen->width(), now.h);
	drawText(clip, *old.f, old.oppX, old.base + off, old.opp, dim); // falls out downwards
	drawText(clip, *now.f, now.oppX, now.base - now.h + off, now.opp, dim);
}

// --- golden_goal ------------------------------------------------------------------------------

// a pulsing gold frame that flashes, the words big and white
void Display::animGoldenGoal(uint32_t t) {
	Color gold = d_->mono() ? kWhite : Color::rgb(255, 196, 0);
	int w = d_->width(), h = d_->height();
	int base = h / 20 + 1;
	// an even beat: 4 pulses, the frame grows and shrinks smoothly (a cosine), no jumps
	float beat = 0.5f - 0.5f * cosf((float)(t % 525) / 525.0f * 6.2832f);
	int th = base + (int)(beat * base * 2 + 0.5f);
	for (int i = 0; i < th; i++) d_->rect(i, i, w - 2 * i, h - 2 * i, gold);
	int m = base * 3 + 2;
	drawBigText(m, h - 2 * m, text("golden_goal"), kWhite);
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

// only the score sinks, all the way down behind the bottom line (which stays, black with its
// text), and comes back in from above
void Display::animLose(uint32_t t) {
	hideScore_ = true;
	drawBase(anim_.start + t);
	hideScore_ = false;
	int bx, by, bw, bh;
	scoreBox(bx, by, bw, bh);
	int dy;
	if (t < 1500)
		dy = (int)(easeIn(span(t, 200, 1300)) * bh);
	else
		dy = -(int)((1 - easeOut(span(t, 1500, 2000))) * bh);
	if (dy >= bh) return;
	Canvas* screen = d_;
	View v(*screen, 0, dy, bx, by, bw, bh); // clipped to the score's box: the lines cover it
	d_ = &v;
	drawScore(bx, by, bw, bh);
	d_ = screen;
	// it dithers to black on the way down, and back in on the way up
	float lit = t < 1500 ? 1 - span(t, 200, 1100) : span(t, 1500, 1900);
	fadeRect(bx, by, bw, bh, (int)(lit * 16));
}

// a rainbow washes over the screen; behind it the word, white on black
void Display::animDrawRainbow(uint32_t t) {
	int w = d_->width(), h = d_->height();
	static const Color bow[] = {Color::rgb(228, 3, 3),  Color::rgb(255, 140, 0), Color::rgb(255, 237, 0),
	                            Color::rgb(0, 128, 38), Color::rgb(0, 77, 255),  Color::rgb(117, 7, 135)};
	const int nb = 6;
	int band = (w + h) / 16 + 2;             // one colour's width
	int slant = h / 2;                       // the bands lean to the right
	float p = easeInOut(span(t, 0, 1100));   // the wash: from off the left to off the right
	int front = (int)(p * (w + slant + nb * band * 2)) - slant; // the right edge of the rainbow
	if (t >= 1900) {                         // back to the score
		drawBase(anim_.start + t);
		fadeTo((int)(16 * span(t, 1900, 2400)));
		return;
	}
	if (front < w + slant) drawBase(anim_.start + t);
	for (int y = 0; y < h; y++) {
		int lean = (h - y) * slant / (h ? h : 1);
		for (int x = 0; x < w; x++) {
			int d = front + lean - x; // how far behind the front
			if (d < 0) continue;      // not reached yet: the layout
			int i = d / band;
			if (i >= nb) {            // passed: black, for the word
				d_->set(x, y, kBlack);
				continue;
			}
			Color c = bow[i];
			if (d_->mono()) c = bayer(x, y) < 4 + i * 2 ? kWhite : kBlack; // stripes of dither
			d_->set(x, y, c);
		}
	}
	// the word, where the rainbow has passed
	Canvas* screen = d_;
	int clipW = front - nb * band;
	if (clipW > 0) {
		View v(*screen, 0, 0, 0, 0, clipW < w ? clipW : w, h);
		d_ = &v;
		drawBigText(h / 6, h - h / 3, text("draw"), kWhite);
		d_ = screen;
	}
}

// the dove: 16 × 10 pixels, facing right, two wing beats
static const char* const kDove[2][10] = {
    {"......##........", ".......###......", "........####....", ".........###.##.", "##.......#######",
     ".##############.", "..############..", "....########....", "................", "................"},
    {"................", "................", "............##..", "...........####.", "##.....#########",
     ".##############.", "..############..", "....#####.......", "......####......", "........##......"},
};

// the screen dithers to black, a white dove flies across and pulls the word in on a string, lets
// it go in the middle and flies off
void Display::animDrawDove(uint32_t t) {
	int w = d_->width(), h = d_->height();
	if (t >= 2700) { // back to the score
		drawBase(anim_.start + t);
		fadeTo((int)(16 * span(t, 2700, 3200)));
		return;
	}
	drawBase(anim_.start + t);
	fadeTo(16 - (int)(16 * span(t, 0, 500)));
	if (t < 300) return;
	// the word as big as the rainbow's (the same box), it ends up in the middle
	int boxY = h / 6, boxH = h - h / 3;
	BigText b = bigText(text("draw"), w - 4, boxH, look_.smooth);
	int tw = 0;
	for (int i = 0; i < b.lines; i++) {
		int lw = textWidth(*b.f, b.line[i]) * b.scale;
		if (lw > tw) tw = lw;
	}
	int lh = b.f->lineHeight * b.scale;
	int ty = boxY + (boxH - b.height()) / 2;   // the word's top
	int sc = lh * 7 / 100 + 1;                 // the dove: about 70 % of a line tall
	int dw = 16 * sc;
	int gap = dw / 2;
	int stop = (w - tw) / 2;                   // where the word stays
	float p = span(t, 300, 2300);
	int dx = -dw + (int)(p * (w + dw + tw + gap + dw)) - tw - gap; // the dove's left edge
	int tx = dx - gap - tw;                    // the word hangs behind
	bool released = tx >= stop;
	if (released) tx = stop;
	int dy = ty + b.height() / 2 - 5 * sc + (int)(sinf(t * 0.008f) * lh / 8); // level with the word, bobbing
	// the string from the word to the dove's tail
	if (!released) d_->line(tx + tw, ty + b.height() / 2, dx + sc, dy + 5 * sc, kWhite);
	for (int i = 0; i < b.lines; i++) {
		int lw = textWidth(*b.f, b.line[i]) * b.scale;
		drawText(*d_, *b.f, tx + (tw - lw) / 2, ty + i * lh + b.f->ascent * b.scale, b.line[i], kWhite, b.scale);
	}
	const char* const* frame = kDove[(t / 150) % 2];
	for (int y = 0; y < 10; y++)
		for (int x = 0; x < 16; x++)
			if (frame[y][x] == '#') d_->fillRect(dx + x * sc, dy + y * sc, sc, sc, kWhite);
}

// --- shutout ----------------------------------------------------------------------------------

// "the destruction": the 0 cracks and falls apart (the opponent's when this side won, the own
// one when it lost)
void Display::animShutout(uint32_t t, bool win) {
	ScoreLayout l = scoreLayout(score_, true);
	Color own = kWhite, opp = kWhite; // text is always white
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
	// the 0's real pixels: its glyph can reach below the baseline and above the ascent
	const Glyph* g0 = l.f->find('0');
	int zy = g0 ? l.base - g0->top : l.base - l.f->ascent, zh = g0 ? g0->h : l.f->ascent;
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

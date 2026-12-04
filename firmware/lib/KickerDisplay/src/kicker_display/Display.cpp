#include "Display.h"

#include <stdio.h>

#include "Text.h"

namespace kd {

static const Color kBlack = Color::rgb(0, 0, 0);
static const Color kWhite = Color::rgb(255, 255, 255);

const char* defaultText(const std::string& key) {
	static const std::map<std::string, const char*> d = {
	    {"paused", "Paused"},         {"golden_goal", "Golden goal"},  {"waiting", "Waiting for players"},
	    {"kickoff_in", "Kickoff in"}, {"return_ball", "Put the ball in a goal"}, {"unknown_coin", "Unknown coin"},
	    {"winner", "Winner"},         {"draw", "Draw"},                {"no_server", "No server"},
	    {"sleeping", "Sleeping"},     {"comeback", "Comeback!"}};
	auto it = d.find(key);
	return it == d.end() ? "" : it->second;
}

void Look::merge(JsonObjectConst d) {
	if (d["font"].is<const char*>()) smooth = std::string(d["font"].as<const char*>()) == "smooth";
	auto list = [](JsonVariantConst v, std::vector<std::string>& out) {
		if (!v.is<JsonArrayConst>()) return;
		out.clear();
		for (JsonVariantConst e : v.as<JsonArrayConst>())
			if (e.is<const char*>()) out.push_back(e.as<const char*>());
	};
	list(d["top"], top);
	list(d["bottom"], bottom);
	if (d["score"].is<const char*>()) ownScoreOnly = std::string(d["score"].as<const char*>()) == "own";
	if (d["alerts"].is<const char*>()) alertBars = std::string(d["alerts"].as<const char*>()) != "plain";
	if (d["names"].is<const char*>()) namesTurns = std::string(d["names"].as<const char*>()) == "turns";
	if (d["sep"].is<const char*>()) sep = d["sep"].as<const char*>();
	if (d["abbrev"].is<const char*>()) {
		std::string a = d["abbrev"].as<const char*>();
		abbrev = a == "fit" ? 'f' : a == "never" ? 'n' : 'a';
	}
	if (d["frame"].is<const char*>()) {
		std::string f = d["frame"].as<const char*>();
		frame = f == "strip" ? 's' : f == "none" ? 'n' : 'r';
	}
	if (d["turn_s"].is<int>()) {
		int t = d["turn_s"].as<int>();
		turnMs = (uint32_t)(t < 1 ? 1 : t > 10 ? 10 : t) * 1000;
	}
}

Display::Display(Canvas& c) : c_(c), d_(&c), team_(kWhite), opp_(kWhite) {}

const std::string& Display::text(const std::string& key) const {
	static std::string tmp;
	auto it = txt_.find(key);
	if (it != txt_.end()) return it->second;
	tmp = defaultText(key);
	return tmp;
}

void Display::config(JsonObjectConst d) {
	if (JsonObjectConst t = d["team"]) {
		teamName_ = t["name"] | teamName_.c_str();
		team_ = Color::hex(t["col"] | "", team_);
	}
	if (JsonObjectConst o = d["opp"]) {
		oppName_ = o["name"] | oppName_.c_str();
		opp_ = Color::hex(o["col"] | "", opp_);
	}
	if (d["lang"].is<const char*>()) lang_ = d["lang"].as<const char*>();
	if (JsonObjectConst t = d["txt"])
		for (JsonPairConst kv : t)
			if (kv.value().is<const char*>()) txt_[kv.key().c_str()] = kv.value().as<const char*>();
	if (JsonObjectConst l = d["look"]) look_.merge(l);
}

void Display::state(JsonObjectConst d, uint32_t now) {
	hasState_ = true;
	phase_ = d["ph"] | "idle";
	JsonArrayConst s = d["s"];
	int s0 = s[0] | 0, s1 = s[1] | 0;
	if (s0 != score_[0] || s1 != score_[1]) {
		prevScore_[0] = score_[0], prevScore_[1] = score_[1];
		scoreAt_ = now;
	}
	score_[0] = s0;
	score_[1] = s1;
	playerCount_ = 0;
	for (JsonObjectConst p : d["pl"].as<JsonArrayConst>()) {
		if (playerCount_ == 2) break;
		Player& pl = players_[playerCount_++];
		pl.name = p["n"] | "";
		pl.color = Color::hex(p["col"] | "", kWhite);
		pl.img = p["img"] | "";
	}
	JsonObjectConst clk = d["clk"];
	hasClock_ = !clk.isNull();
	clockLeft_ = clk["left_ms"] | 0;
	clockRuns_ = clk["run"] | false;
	clockAt_ = now;
	msg_ = d["msg"] | "";
}

void Display::setConnected(bool connected, uint32_t) { connected_ = connected; }
void Display::setAsleep(bool asleep, uint32_t now) {
	if (asleep == asleep_) return;
	asleep_ = asleep;
	const char* name = asleep ? "sleep" : "wake";
	if (anim_.name == name && animating(now) && now - anim_.start < 1000) return; // the server's pick came first
	anim(name, now);
}

uint32_t Display::clockLeftAt(uint32_t now) const {
	if (!clockRuns_) return clockLeft_;
	uint32_t gone = now - clockAt_;
	return gone >= clockLeft_ ? 0 : clockLeft_ - gone;
}

// messages that need attention get a filled bar (look alerts "bar")
bool Display::msgIsAlert() const {
	return look_.alertBars && (msg_ == "paused" || msg_ == "golden_goal" || msg_ == "unknown_coin" ||
	                           msg_ == "return_ball" || msg_ == "winner");
}

bool Display::scored() const { return phase_ == "playing" || phase_ == "paused" || phase_ == "finished"; }

void Display::render(uint32_t now) {
	setAntialias(look_.smooth); // grey edges only with the smooth look
	d_ = &c_;
	shown_ = score_;
	c_.clear(kBlack);
	if (!connected_) {
		drawNoServer();
		return;
	}
	bool anim = animating(now);
	if (!anim && asleep_) return;
	drawFramed(now, anim);
	d_ = &c_;
	shown_ = score_;
	hideScore_ = false;
}

// On colour screens the side's colour goes around the picture (a ring) or above it (a strip) –
// never into the text, so every side colour stays readable (owner, 2026-12-04).
int Display::frameWidth() const {
	if (c_.mono() || look_.frame == 'n') return 0;
	int m = c_.width() < c_.height() ? c_.width() : c_.height();
	return m / 40 < 2 ? 2 : m / 40;
}

void Display::drawFramed(uint32_t now, bool anim) {
	int t = frameWidth();
	if (t == 0) {
		anim ? drawAnim(now) : drawBase(now);
		return;
	}
	int w = c_.width(), h = c_.height();
	View inner = look_.frame == 's' ? View::inset(c_, 0, t + 1, w, h - t - 1) : View::inset(c_, t + 1, t + 1, w - 2 * t - 2, h - 2 * t - 2);
	if (look_.frame == 's')
		c_.fillRect(0, 0, w, t, team_);
	else
		for (int i = 0; i < t; i++) c_.rect(i, i, w - 2 * i, h - 2 * i, team_);
	d_ = &inner;
	anim ? drawAnim(now) : drawBase(now);
}

void Display::drawBase(uint32_t now) {
	if (d_->height() < 48)
		drawTiny(now);
	else
		drawBands(now);
}

// where a text starts so that `pivot` (the clock's colon, the names' separator) is in the middle
// of w – centred as a whole if it has none, or if a side would stick out
static int pivotX(const Font& f, const std::string& s, const std::string& pivot, int w, int scale) {
	int centred = (w - textWidth(f, s) * scale) / 2;
	size_t c = pivot.empty() ? std::string::npos : s.find(pivot);
	if (c == std::string::npos) return centred;
	int x = (w - textWidth(f, pivot) * scale) / 2 - textWidth(f, s.substr(0, c)) * scale;
	if (x < 1 || x + textWidth(f, s) * scale > w - 1) return centred;
	return x;
}

// "Anna Peterson" → "Anna P.", "Jens Kurt Rowling" → "Jens K. R."
static std::string abbreviate(const std::string& name) {
	size_t sp = name.find(' ');
	if (sp == std::string::npos) return name;
	std::string out = name.substr(0, sp);
	size_t i = sp;
	while (i < name.size()) {
		while (i < name.size() && name[i] == ' ') i++;
		if (i >= name.size()) break;
		size_t start = i;
		nextCodePoint(name, i); // the first letter, whatever its length in UTF-8
		out += " " + name.substr(start, i - start) + ".";
		while (i < name.size() && name[i] != ' ') i++;
	}
	return out;
}

static std::string clockText(uint32_t ms) {
	uint32_t s = (ms + 999) / 1000; // 0:01 until the end, then 0:00
	char buf[16];
	snprintf(buf, sizeof buf, "%u:%02u", (unsigned)(s / 60), (unsigned)(s % 60));
	return buf;
}

// the players' names: together if they fit (and the look wants it), else taking turns
std::string Display::players(uint32_t now, int width, const Font& f) const {
	if (playerCount_ == 0) return "";
	std::string n[2];
	for (int i = 0; i < playerCount_ && i < 2; i++) {
		n[i] = players_[i].name;
		if (look_.abbrev == 'a') n[i] = abbreviate(n[i]);
	}
	auto fits = [&](const std::string& s) { return textWidth(f, s) <= width; };
	if (playerCount_ == 1) return look_.abbrev == 'f' && !fits(n[0]) ? abbreviate(n[0]) : n[0];
	if (!look_.namesTurns) {
		std::string both = n[0] + look_.sep + n[1];
		if (fits(both)) return both;
		if (look_.abbrev == 'f') { // shortened, if that fits
			both = abbreviate(n[0]) + look_.sep + abbreviate(n[1]);
			if (fits(both)) return both;
		}
	}
	std::string one = n[(now / look_.turnMs) % 2];
	return look_.abbrev == 'f' && !fits(one) ? abbreviate(one) : one;
}

Display::Slot Display::slot(const std::vector<std::string>& prefs, uint32_t now, int width, int lineH) const {
	const Font& f = textFont(lineH, look_.smooth);
	for (const std::string& p : prefs) {
		if (p == "none") return Slot{};
		if (p == "msg" && !msg_.empty()) return Slot{text(msg_), msgIsAlert(), ""};
		if (p == "clock" && hasClock_ && phase_ != "pregame") return Slot{clockText(clockLeftAt(now)), false, ":"};
		if (p == "team" && !teamName_.empty()) return Slot{teamName_, false, ""};
		if (p == "players" && playerCount_ > 0) return Slot{players(now, width, f), false, look_.sep};
	}
	return Slot{};
}

// --- drawing helpers --------------------------------------------------------------------------

void Display::drawCentered(const Font& f, int y, const std::string& s, Color col, int x, int w) {
	if (w < 0) w = d_->width();
	std::string t = fitText(f, s, w - 2);
	drawText(*d_, f, x + (w - textWidth(f, t)) / 2, y, t, col);
}

// a one-line band: the text centred, on a filled bar if it's an alert
void Display::drawBand(int y, int h, const Slot& sl) {
	if (sl.text.empty()) return;
	const Font& f = textFont(h, look_.smooth);
	if (sl.alert) d_->fillRect(0, y, d_->width(), h, kWhite);
	int base = y + (h - f.lineHeight) / 2 + f.ascent;
	if (!sl.pivot.empty() && textWidth(f, sl.text) <= d_->width() - 2) {
		drawText(*d_, f, pivotX(f, sl.text, sl.pivot, d_->width(), 1), base, sl.text, sl.alert ? kBlack : kWhite);
		return;
	}
	drawCentered(f, base, sl.text, sl.alert ? kBlack : kWhite);
}

// the score box of the layout (drawTiny, drawBands)
void Display::scoreBox(int& x, int& y, int& w, int& h) const {
	x = 0, w = d_->width();
	if (d_->height() < 48) {
		y = 0, h = d_->height();
		return;
	}
	int band = textFont(d_->height() / 5, look_.smooth).lineHeight;
	band = band < d_->height() / 5 ? band + 2 : band;
	y = band, h = d_->height() - 2 * band;
}

Display::ScoreLayout Display::scoreLayout(const int* score, bool both) const {
	ScoreLayout l;
	scoreBox(l.x, l.y, l.w, l.h);
	l.own = std::to_string(score[0]);
	if (both) l.colon = ":", l.opp = std::to_string(score[1]);
	// both: the colon stays in the middle, whatever the numbers – the font is chosen for the
	// longer number on both sides
	size_t n = l.own.size() > l.opp.size() ? l.own.size() : l.opp.size();
	std::string widest = both ? std::string(n, '0') + ":" + std::string(n, '0') : l.own;
	l.f = &digitFont(l.h - 2, l.w - 4, widest);
	l.ownW = textWidth(*l.f, l.own);
	l.oppW = textWidth(*l.f, l.opp);
	if (both) {
		int cw = textWidth(*l.f, l.colon);
		l.colonX = l.x + (l.w - cw) / 2;
		l.ownX = l.colonX - l.ownW;
		l.oppX = l.colonX + cw;
	} else {
		l.ownX = l.x + (l.w - l.ownW) / 2;
		l.colonX = l.oppX = l.ownX + l.ownW;
	}
	l.base = l.y + (l.h - l.f->ascent) / 2 + l.f->ascent;
	return l;
}

void Display::drawScoreLayout(const ScoreLayout& l, Color own, Color opp) {
	drawText(*d_, *l.f, l.ownX, l.base, l.own, own);
	drawText(*d_, *l.f, l.colonX, l.base, l.colon, opp);
	drawText(*d_, *l.f, l.oppX, l.base, l.opp, opp);
}

void Display::drawScore(int, int, int, int) {
	if (hideScore_) return;
	drawScoreLayout(scoreLayout(shown_, !look_.ownScoreOnly), kWhite, kWhite); // text is always white
}

// the largest text that fits a box, on one line (or two, if that's bigger)
void Display::drawBigText(int y, int h, const std::string& s, Color col, const std::string& pivot) {
	int w = d_->width() - 4;
	BigText b = bigText(s, w, h, look_.smooth);
	if (b.scale == 1 && b.lines == 1 && textWidth(*b.f, s) > w) { // too long even small: cut short
		std::string lines[2];
		int n = wrapText(*b.f, s, w, lines, 2);
		int top = y + (h - n * b.f->lineHeight) / 2;
		for (int i = 0; i < n; i++) drawCentered(*b.f, top + i * b.f->lineHeight + b.f->ascent, lines[i], col);
		return;
	}
	int lh = b.f->lineHeight * b.scale;
	int top = y + (h - b.height()) / 2;
	for (int i = 0; i < b.lines; i++) {
		int tw = textWidth(*b.f, b.line[i]) * b.scale;
		int x = pivotX(*b.f, b.line[i], pivot, d_->width(), b.scale);
		(void)tw;
		drawText(*d_, *b.f, x, top + i * lh + b.f->ascent * b.scale, b.line[i], col, b.scale);
	}
}

void Display::drawNoServer() {
	const std::string& s = text("no_server");
	drawBigText(0, d_->height(), s, kWhite);
}

// --- layouts ----------------------------------------------------------------------------------

// tiny (height < 48, e.g. 128×32): one thing at a time – the main thing (score, countdown, the
// side's name) and the first thing of the top line take turns
void Display::drawTiny(uint32_t now) {
	int w = d_->width(), h = d_->height();
	Slot sl = slot(look_.top, now, w - 2, h);
	bool turn = !sl.text.empty() && (now / look_.turnMs) % 2 == 1;
	if (turn) {
		Color fg = kWhite;
		if (sl.alert) {
			d_->fillRect(0, 0, w, h, kWhite);
			fg = kBlack;
		}
		drawBigText(0, h, sl.text, fg, sl.pivot);
		return;
	}
	if (phase_ == "pregame" && hasClock_) {
		std::string t = std::to_string((clockLeftAt(now) + 999) / 1000);
		const Font& f = digitFont(h - 2, w, t);
		drawText(*d_, f, (w - textWidth(f, t)) / 2, (h - f.ascent) / 2 + f.ascent, t, kWhite);
		return;
	}
	if (!scored()) {
		drawBigText(0, h, teamName_, kWhite);
		return;
	}
	drawScore(0, 0, w, h);
}

// small and up (height ≥ 48, e.g. 128×64): the top line, the main thing, the bottom line – the
// lines show what the look prefers (spec 12 §4.2)
void Display::drawBands(uint32_t now) {
	int w = d_->width(), h = d_->height();
	int band = textFont(h / 5, look_.smooth).lineHeight;
	band = band < h / 5 ? band + 2 : band;
	int mid = h - 2 * band;
	drawBand(0, band, slot(look_.top, now, w - 2, band));
	drawBand(band + mid, band, slot(look_.bottom, now, w - 2, band));
	if (phase_ == "pregame" && hasClock_) { // the kickoff countdown
		std::string t = std::to_string((clockLeftAt(now) + 999) / 1000);
		const Font& f = digitFont(mid - 2, w, t);
		drawText(*d_, f, (w - textWidth(f, t)) / 2, band + (mid - f.ascent) / 2 + f.ascent, t, kWhite);
	} else if (scored()) {
		drawScore(0, band, w, mid);
	} else {
		drawBigText(band, mid, teamName_, kWhite);
	}
}

bool Display::textFits(const std::string& s) const {
	int w = c_.width(), h = c_.height();
	if (h >= 48) { // a band line
		int x, y, bw, bh;
		scoreBox(x, y, bw, bh);
		return textWidth(textFont(y, look_.smooth), s) <= w - 2; // drawBand: the band font, fitText(w - 2)
	}
	// tiny: the largest font on one line, or two lines (drawBigText)
	if (textWidth(look_.smooth ? kSmoothFonts[0] : kTextFonts[0], s) <= w - 4) return true;
	std::string lines[3];
	int n = wrapText(textFont(h / 2, look_.smooth), s, w - 4, lines, 3);
	if (n > 2) return false;
	std::string joined = n == 2 ? lines[0] + " " + lines[1] : lines[0];
	return joined == s;
}

} // namespace kd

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
	    {"sleeping", "Sleeping"}};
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
	anim(asleep ? "sleep" : "wake", now);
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
	d_ = &c_;
	shown_ = score_;
	c_.clear(kBlack);
	if (!connected_) {
		drawNoServer();
		return;
	}
	if (animating(now)) {
		drawAnim(now);
		d_ = &c_;
		shown_ = score_;
		return;
	}
	if (asleep_) return;
	drawBase(now);
}

void Display::drawBase(uint32_t now) {
	if (d_->height() < 48)
		drawTiny(now);
	else
		drawBands(now);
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
	if (playerCount_ == 1) return players_[0].name;
	std::string both = players_[0].name + look_.sep + players_[1].name;
	if (!look_.namesTurns && textWidth(f, both) <= width) return both;
	return players_[(now / look_.turnMs) % 2].name;
}

Display::Slot Display::slot(const std::vector<std::string>& prefs, uint32_t now, int width, int lineH) const {
	const Font& f = textFont(lineH, look_.smooth);
	for (const std::string& p : prefs) {
		if (p == "none") return Slot{};
		if (p == "msg" && !msg_.empty()) return Slot{text(msg_), msgIsAlert()};
		if (p == "clock" && hasClock_ && phase_ != "pregame") return Slot{clockText(clockLeftAt(now)), false};
		if (p == "team" && !teamName_.empty()) return Slot{teamName_, false};
		if (p == "players" && playerCount_ > 0) return Slot{players(now, width, f), false};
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
	drawCentered(f, base, sl.text, sl.alert ? kBlack : kWhite);
}

// the score box of the layout (drawTiny, drawBands)
void Display::scoreBox(int& x, int& y, int& w, int& h) const {
	x = 0, w = c_.width();
	if (c_.height() < 48) {
		y = 0, h = c_.height();
		return;
	}
	int band = textFont(c_.height() / 5, look_.smooth).lineHeight;
	band = band < c_.height() / 5 ? band + 2 : band;
	y = band, h = c_.height() - 2 * band;
}

Display::ScoreLayout Display::scoreLayout(const int* score, bool both) const {
	ScoreLayout l;
	scoreBox(l.x, l.y, l.w, l.h);
	l.own = std::to_string(score[0]);
	if (both) l.colon = ":", l.opp = std::to_string(score[1]);
	std::string s = l.own + l.colon + l.opp;
	l.f = &digitFont(l.h - 2, l.w - 4, s);
	l.ownW = textWidth(*l.f, l.own);
	l.oppW = textWidth(*l.f, l.opp);
	int tw = textWidth(*l.f, s);
	l.ownX = l.x + (l.w - tw) / 2;
	l.colonX = l.ownX + l.ownW;
	l.oppX = l.colonX + textWidth(*l.f, l.colon);
	l.base = l.y + (l.h - l.f->ascent) / 2 + l.f->ascent;
	return l;
}

void Display::drawScoreLayout(const ScoreLayout& l, Color own, Color opp) {
	drawText(*d_, *l.f, l.ownX, l.base, l.own, own);
	drawText(*d_, *l.f, l.colonX, l.base, l.colon, opp);
	drawText(*d_, *l.f, l.oppX, l.base, l.opp, opp);
}

void Display::drawScore(int, int, int, int) {
	Color col = d_->mono() ? kWhite : team_;
	drawScoreLayout(scoreLayout(shown_, !look_.ownScoreOnly), col, col);
}

// the largest text that fits a box, on one line (or two, if that's bigger)
void Display::drawBigText(int y, int h, const std::string& s, Color col) {
	const Font* fonts = look_.smooth ? kSmoothFonts : kTextFonts;
	int nf = look_.smooth ? kSmoothFontCount : kTextFontCount;
	const Font* best = &fonts[0];
	for (int i = 0; i < nf; i++)
		if (fonts[i].lineHeight <= h && textWidth(fonts[i], s) <= d_->width() - 4) best = &fonts[i];
	if (textWidth(*best, s) > d_->width() - 4) { // too long even small: two lines
		const Font& f = textFont(h / 2, look_.smooth);
		std::string lines[2];
		int n = wrapText(f, s, d_->width() - 4, lines, 2);
		int top = y + (h - n * f.lineHeight) / 2;
		for (int i = 0; i < n; i++) drawCentered(f, top + i * f.lineHeight + f.ascent, lines[i], col);
		return;
	}
	drawCentered(*best, y + (h - best->lineHeight) / 2 + best->ascent, s, col);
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
		drawBigText(0, h, sl.text, fg);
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

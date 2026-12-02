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

Display::Display(Canvas& c) : c_(c), team_(kWhite), opp_(kWhite) {}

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
	score_[0] = s[0] | 0;
	score_[1] = s[1] | 0;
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
void Display::setAsleep(bool asleep) { asleep_ = asleep; }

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
	c_.clear(kBlack);
	if (asleep_) return;
	if (!connected_) {
		drawNoServer();
		return;
	}
	if (c_.height() < 48)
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
	if (w < 0) w = c_.width();
	std::string t = fitText(f, s, w - 2);
	drawText(c_, f, x + (w - textWidth(f, t)) / 2, y, t, col);
}

// a one-line band: the text centred, on a filled bar if it's an alert
void Display::drawBand(int y, int h, const Slot& sl) {
	if (sl.text.empty()) return;
	const Font& f = textFont(h, look_.smooth);
	if (sl.alert) c_.fillRect(0, y, c_.width(), h, kWhite);
	int base = y + (h - f.lineHeight) / 2 + f.ascent;
	drawCentered(f, base, sl.text, sl.alert ? kBlack : kWhite);
}

static std::string scoreText(int own, int opp, bool ownOnly) {
	char buf[24];
	if (ownOnly)
		snprintf(buf, sizeof buf, "%d", own);
	else
		snprintf(buf, sizeof buf, "%d:%d", own, opp);
	return buf;
}

void Display::drawScore(int x, int y, int w, int h) {
	std::string s = scoreText(score_[0], score_[1], look_.ownScoreOnly);
	const Font& f = digitFont(h - 2, w - 4, s);
	int tw = textWidth(f, s);
	int base = y + (h - f.ascent) / 2 + f.ascent;
	drawText(c_, f, x + (w - tw) / 2, base, s, c_.mono() ? kWhite : team_);
}

// the largest text that fits a box, on one line (or two, if that's bigger)
void Display::drawBigText(int y, int h, const std::string& s, Color col) {
	const Font* fonts = look_.smooth ? kSmoothFonts : kTextFonts;
	int nf = look_.smooth ? kSmoothFontCount : kTextFontCount;
	const Font* best = &fonts[0];
	for (int i = 0; i < nf; i++)
		if (fonts[i].lineHeight <= h && textWidth(fonts[i], s) <= c_.width() - 4) best = &fonts[i];
	if (textWidth(*best, s) > c_.width() - 4) { // too long even small: two lines
		const Font& f = textFont(h / 2, look_.smooth);
		std::string lines[2];
		int n = wrapText(f, s, c_.width() - 4, lines, 2);
		int top = y + (h - n * f.lineHeight) / 2;
		for (int i = 0; i < n; i++) drawCentered(f, top + i * f.lineHeight + f.ascent, lines[i], col);
		return;
	}
	drawCentered(*best, y + (h - best->lineHeight) / 2 + best->ascent, s, col);
}

void Display::drawNoServer() {
	const std::string& s = text("no_server");
	drawBigText(0, c_.height(), s, kWhite);
}

// --- layouts ----------------------------------------------------------------------------------

// tiny (height < 48, e.g. 128×32): one thing at a time – the main thing (score, countdown, the
// side's name) and the first thing of the top line take turns
void Display::drawTiny(uint32_t now) {
	int w = c_.width(), h = c_.height();
	Slot sl = slot(look_.top, now, w - 2, h);
	bool turn = !sl.text.empty() && (now / look_.turnMs) % 2 == 1;
	if (turn) {
		Color fg = kWhite;
		if (sl.alert) {
			c_.fillRect(0, 0, w, h, kWhite);
			fg = kBlack;
		}
		drawBigText(0, h, sl.text, fg);
		return;
	}
	if (phase_ == "pregame" && hasClock_) {
		std::string t = std::to_string((clockLeftAt(now) + 999) / 1000);
		const Font& f = digitFont(h - 2, w, t);
		drawText(c_, f, (w - textWidth(f, t)) / 2, (h - f.ascent) / 2 + f.ascent, t, kWhite);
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
	int w = c_.width(), h = c_.height();
	int band = textFont(h / 5, look_.smooth).lineHeight;
	band = band < h / 5 ? band + 2 : band;
	int mid = h - 2 * band;
	drawBand(0, band, slot(look_.top, now, w - 2, band));
	drawBand(band + mid, band, slot(look_.bottom, now, w - 2, band));
	if (phase_ == "pregame" && hasClock_) { // the kickoff countdown
		std::string t = std::to_string((clockLeftAt(now) + 999) / 1000);
		const Font& f = digitFont(mid - 2, w, t);
		drawText(c_, f, (w - textWidth(f, t)) / 2, band + (mid - f.ascent) / 2 + f.ascent, t, kWhite);
	} else if (scored()) {
		drawScore(0, band, w, mid);
	} else {
		drawBigText(band, mid, teamName_, kWhite);
	}
}

} // namespace kd

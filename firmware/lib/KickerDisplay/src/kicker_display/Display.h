// The display core (spec 12 §2, §4): what one side display knows – config, texts, the look, the
// last state – and how it draws it. Plain C++ (no Arduino): the firmware, the browser
// (WebAssembly) and the PC tests run the same code. Time always comes from outside
// (milliseconds), so a frame is a function of what was received and `now`.
#pragma once
#include <ArduinoJson.h>

#include <map>
#include <string>
#include <vector>

#include "Canvas.h"
#include "Font.h"

namespace kd {

struct Player {
	std::string name;
	Color color;
	std::string img; // picture hash, "" = none
};

// How the display shows things (display@1 config `look`, spec 12 §3.1); every field has a default.
struct Look {
	bool smooth = false;                            // font: "pixel" (false) or "smooth"
	std::vector<std::string> top{"msg", "clock", "team"}; // what the top line shows, by preference
	std::vector<std::string> bottom{"players"};     // same for the bottom line
	bool ownScoreOnly = false;                      // score: "both" or "own"
	bool alertBars = true;                          // alerts: "bar" or "plain"
	bool namesTurns = false;                        // names: "together" or "turns"
	std::string sep = " & ";                        // between two names
	uint32_t turnMs = 3000;                         // turn_s
	char abbrev = 'a';                              // names with more words: 'a'lways "Anna P.", 'f'it, 'n'ever
	char frame = 'r';                               // the side's colour (colour screens): 'r'ing, 's'trip, 'n'one

	void merge(JsonObjectConst d); // the keys d has
};

class Display {
public:
	explicit Display(Canvas& c);

	// --- protocol (display@1, spec 01 §10) ---
	void config(JsonObjectConst d);                 // a cfg: merged into the current config
	void state(JsonObjectConst d, uint32_t now);    // a state command
	void setConnected(bool connected, uint32_t now); // false: draws the cached no_server text
	void setAsleep(bool asleep, uint32_t now);       // plays sleep / wake; the screen is off while asleep
	bool asleep() const { return asleep_; }
	bool connected() const { return connected_; }

	// an anim command (spec 01 §10): picks a variant at random, never the last one of that name
	// again; false = an unknown name (the firmware nacks it). A new animation replaces a running one.
	bool anim(const std::string& name, uint32_t now);
	bool anim(const std::string& name, uint32_t now, int variant); // a fixed variant (lab, tests)
	// an anim command with a pick (spec 01 §10): the variant follows from the number, so every
	// display that gets the same pick plays the same variant (both sides of a kickoff, a draw…).
	// If it already plays that animation (sleep / wake, started by the module's own sleep / wake)
	// for less than a second, it switches to the picked variant.
	bool animPick(const std::string& name, uint32_t now, uint32_t pick);
	bool animating(uint32_t now) const;
	void seed(uint32_t s) { rng_ = s ? s : 1; } // variant picks and particles

	// draws the frame for `now` (the whole screen)
	void render(uint32_t now);

	// --- what it knows (tests, the display lab) ---
	const std::string& phase() const { return phase_; }
	const std::string& text(const std::string& key) const;
	int score(int i) const { return score_[i]; }
	const Look& look() const { return look_; }
	// whether a message text shows in full on this screen with this look (else it is shortened);
	// the settings page warns about texts that don't fit (spec 12 §3.2)
	bool textFits(const std::string& s) const;
	const std::string& animName() const { return anim_.name; }
	int animVariant() const { return anim_.variant; }

	// the animations this core plays (p.anims), their variants and lengths
	static const int kAnimCount;
	static const char* const kAnims[];
	static int variants(const std::string& name);
	static uint32_t duration(const std::string& name, int variant);

private:
	Canvas& c_;
	Canvas* d_; // what is drawn on: the screen, or a view onto it (animations)
	// config
	std::string teamName_ = "", oppName_ = "", lang_ = "en";
	Color team_, opp_;
	Look look_;
	std::map<std::string, std::string> txt_;
	// state
	bool hasState_ = false;
	std::string phase_ = "idle", msg_;
	int score_[2] = {0, 0};
	int prevScore_[2] = {0, 0}; // before the last change of the score
	uint32_t scoreAt_ = 0;     // when it changed
	const int* shown_ = score_; // the score that is drawn (animations show the one before)
	bool hideScore_ = false;    // the layout without the score (animations draw it themselves)
	Player players_[2];
	int playerCount_ = 0;
	bool hasClock_ = false, clockRuns_ = false;
	uint32_t clockLeft_ = 0, clockAt_ = 0;
	// connection, power
	bool connected_ = true, asleep_ = false;
	// the running animation
	struct Anim {
		std::string name;
		int variant = -1;
		uint32_t start = 0, dur = 0;
		int from[2] = {0, 0}; // the score before
		uint32_t seed = 0;
	} anim_;
	std::map<std::string, int> lastVariant_;
	std::map<std::string, int> lastPicked_; // by animPick: the same history on every display
	uint32_t rng_ = 0x9e3779b9;
	uint32_t random();

	uint32_t clockLeftAt(uint32_t now) const;
	bool msgIsAlert() const;
	bool scored() const;

	// what a line shows: the first entry of a preference list that has something to show
	struct Slot {
		std::string text;
		bool alert = false;
		std::string pivot; // stays in the middle: the clock's colon, the names' separator
	};
	Slot slot(const std::vector<std::string>& prefs, uint32_t now, int width, int lineH) const;
	std::string players(uint32_t now, int width, const Font& f) const;

	// layouts by size class (spec 12 §4.2)
	void drawBase(uint32_t now); // the layout for the phase
	void drawTiny(uint32_t now);
	void drawBands(uint32_t now);
	void drawNoServer();
	void drawScore(int x, int y, int w, int h);
	// where the score is: the box, the font, and the own / opponent's part of the text
	struct ScoreLayout {
		int x, y, w, h;   // the box
		const Font* f;
		int base;         // baseline
		std::string own, opp, colon; // opp, colon empty for look score "own"
		int ownX, colonX, oppX, ownW, oppW;
	};
	void scoreBox(int& x, int& y, int& w, int& h) const;
	ScoreLayout scoreLayout(const int* score, bool both) const;
	void drawScoreLayout(const ScoreLayout& l, Color own, Color opp);

	// animations (Anim.cpp)
	void drawAnim(uint32_t now);
	void animGoalBurst(uint32_t t);
	void animGoalFlip(uint32_t t);
	void animGoalAgainst(uint32_t t);
	void animGoldenGoal(uint32_t t);
	void animWin(uint32_t t);
	void animLose(uint32_t t);
	void animDrawRainbow(uint32_t t);
	void animDrawDove(uint32_t t);
	void animShutout(uint32_t t, bool win);
	void animKickoff(uint32_t t);
	void animWake(uint32_t t, bool wake);
	// more variants (AnimMore.cpp)
	void animGoalSlot(uint32_t t);
	void animGoalNet(uint32_t t);
	void animGoalJelly(uint32_t t);
	void animGoldenHeart(uint32_t t);
	void animWinFireworks(uint32_t t);
	void animWinTrophy(uint32_t t);
	void animLoseRain(uint32_t t);
	void animShutoutBowl(uint32_t t);
	void animKickoffWhistle(uint32_t t);
	void animSleepZzz(uint32_t t);
	void animComeback(uint32_t t);
	void fadeTo(int level); // keeps the pixels whose dither threshold is below level (0–16)
	void fadeRect(int x, int y, int w, int h, int level);
	void drawCentered(const Font& f, int y, const std::string& s, Color col, int x = 0, int w = -1);
	void drawBand(int y, int h, const Slot& s);
	void drawBigText(int y, int h, const std::string& s, Color col, const std::string& pivot = "");
	void drawFramed(uint32_t now, bool anim); // the side's colour around (look frame), the rest inside
	int frameWidth() const;
};

// the English defaults of the texts (spec 01 §10), used until a config brings others
const char* defaultText(const std::string& key);

} // namespace kd

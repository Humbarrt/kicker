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

	void merge(JsonObjectConst d); // the keys d has
};

class Display {
public:
	explicit Display(Canvas& c);

	// --- protocol (display@1, spec 01 §10) ---
	void config(JsonObjectConst d);                 // a cfg: merged into the current config
	void state(JsonObjectConst d, uint32_t now);    // a state command
	void setConnected(bool connected, uint32_t now); // false: draws the cached no_server text
	void setAsleep(bool asleep);                     // the screen is off while asleep

	// draws the frame for `now` (the whole screen)
	void render(uint32_t now);

	// --- what it knows (tests, the display lab) ---
	const std::string& phase() const { return phase_; }
	const std::string& text(const std::string& key) const;
	int score(int i) const { return score_[i]; }
	const Look& look() const { return look_; }

private:
	Canvas& c_;
	// config
	std::string teamName_ = "", oppName_ = "", lang_ = "en";
	Color team_, opp_;
	Look look_;
	std::map<std::string, std::string> txt_;
	// state
	bool hasState_ = false;
	std::string phase_ = "idle", msg_;
	int score_[2] = {0, 0};
	Player players_[2];
	int playerCount_ = 0;
	bool hasClock_ = false, clockRuns_ = false;
	uint32_t clockLeft_ = 0, clockAt_ = 0;
	// connection, power
	bool connected_ = true, asleep_ = false;

	uint32_t clockLeftAt(uint32_t now) const;
	bool msgIsAlert() const;
	bool scored() const;

	// what a line shows: the first entry of a preference list that has something to show
	struct Slot {
		std::string text;
		bool alert = false;
	};
	Slot slot(const std::vector<std::string>& prefs, uint32_t now, int width, int lineH) const;
	std::string players(uint32_t now, int width, const Font& f) const;

	// layouts by size class (spec 12 §4.2)
	void drawTiny(uint32_t now);
	void drawBands(uint32_t now);
	void drawNoServer();
	void drawScore(int x, int y, int w, int h);
	void drawCentered(const Font& f, int y, const std::string& s, Color col, int x = 0, int w = -1);
	void drawBand(int y, int h, const Slot& s);
	void drawBigText(int y, int h, const std::string& s, Color col);
};

// the English defaults of the texts (spec 01 §10), used until a config brings others
const char* defaultText(const std::string& key);

} // namespace kd

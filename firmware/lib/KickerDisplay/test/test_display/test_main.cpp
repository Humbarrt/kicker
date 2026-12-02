// Display core tests (spec 12 §6): text handling, and snapshots – chosen states rendered to PNG
// and compared byte for byte with test/test_display/snapshots/*.png. After an intended change:
// KD_UPDATE_SNAPSHOTS=1 rewrites them, so the change shows up in review.
#include <ArduinoJson.h>
#include <unity.h>

#include <stdio.h>
#include <stdlib.h>

#include <fstream>
#include <iterator>
#include <string>

#include "Display.h"
#include "Text.h"
#include "png.h"

// The snapshots lie next to this file, wherever the test runs from.
static std::string snapshotDir() {
	std::string f = __FILE__;
	size_t slash = f.find_last_of("/\\");
	return (slash == std::string::npos ? std::string(".") : f.substr(0, slash)) + "/snapshots";
}

using namespace kd;

void setUp() {}
void tearDown() {}

static void test_utf8_and_fit() {
	std::string s = "Jürgen Ölçek";
	size_t i = 0;
	TEST_ASSERT_EQUAL_UINT32('J', nextCodePoint(s, i));
	TEST_ASSERT_EQUAL_UINT32(0xFC, nextCodePoint(s, i)); // ü
	std::string broken = "a\xC3";
	i = 1;
	TEST_ASSERT_EQUAL_UINT32(0xFFFD, nextCodePoint(broken, i));
	TEST_ASSERT_EQUAL(2, (int)i);

	const Font& f = textFont(12); // spleen 6x12
	TEST_ASSERT_EQUAL(6 * 5, textWidth(f, "Hallo"));
	std::string fit = fitText(f, "Maximilian Humpert", 60);
	TEST_ASSERT_TRUE(textWidth(f, fit) <= 60);
	TEST_ASSERT_EQUAL_STRING("Maximili..", fit.c_str()); // no ellipsis glyph in Spleen: ".."
	TEST_ASSERT_EQUAL_STRING("Anna", fitText(f, "Anna", 60).c_str());

	std::string lines[2];
	TEST_ASSERT_EQUAL(2, wrapText(f, "Put the ball in a goal", 80, lines, 2));
	TEST_ASSERT_EQUAL_STRING("Put the ball", lines[0].c_str());
	TEST_ASSERT_EQUAL_STRING("in a goal", lines[1].c_str());
}

static void test_fonts_fit() {
	TEST_ASSERT_EQUAL_STRING("spleen_6x12", textFont(12).name);
	TEST_ASSERT_EQUAL_STRING("spleen_5x8", textFont(3).name); // the smallest when nothing fits
	std::string score = "10:9";
	const Font& d = digitFont(40, 128, score);
	TEST_ASSERT_TRUE(d.ascent <= 40);
	TEST_ASSERT_TRUE(textWidth(d, "10:9") <= 128);
	// tabular digits: a changing score doesn't move
	TEST_ASSERT_EQUAL(textWidth(d, "1"), textWidth(d, "8"));
}

// --- snapshots --------------------------------------------------------------------------------

struct Case {
	const char* name;
	int w, h;
	const char* cfg;
	const char* state; // nullptr = no state yet
	uint32_t now;      // ms after the state arrived
	bool connected;
};

static const char* kCfg = R"({"team":{"name":"Red Devils","col":"#c0392b"},"opp":{"name":"Blue","col":"#2980b9"},"lang":"en"})";
static const char* kCfgOwn = R"({"team":{"name":"Red Devils","col":"#c0392b"},"look":{"score":"own"}})";
// one case per look option (spec 12 §6: the defaults plus each option once)
static const char* kCfgSmooth = R"({"team":{"name":"Red Devils","col":"#c0392b"},"look":{"font":"smooth"}})";
static const char* kCfgSwapped = R"({"team":{"name":"Red Devils","col":"#c0392b"},"look":{"top":["clock","team"],"bottom":["msg","players"]}})";
static const char* kCfgPlain = R"({"team":{"name":"Red Devils","col":"#c0392b"},"look":{"alerts":"plain"}})";
static const char* kCfgTurns = R"({"team":{"name":"Red Devils","col":"#c0392b"},"look":{"names":"turns","turn_s":5}})";
static const char* kCfgSep = R"({"team":{"name":"Red Devils","col":"#c0392b"},"look":{"sep":" \u2022 "}})";
static const char* kCfgEmpty = R"({"team":{"name":"Red Devils","col":"#c0392b"},"look":{"top":["none"],"bottom":["none"]}})";
static const char* kCfgDe = R"({"team":{"name":"Heim","col":"#c0392b"},"lang":"de","txt":{"waiting":"Warte auf Spieler","no_server":"Kein Server","paused":"Pause","winner":"Sieger","golden_goal":"Golden Goal","kickoff_in":"Anstoß in","unknown_coin":"Unbekannte Münze"}})";

#define TWO R"("pl":[{"n":"Anna","col":"#e4572e","img":null},{"n":"Ben","col":"#29335c","img":null}])"
#define LONG R"("pl":[{"n":"Maximilian","col":"#e4572e","img":null},{"n":"Alexandra","col":"#29335c","img":null}])"

static const Case kCases[] = {
    {"idle", 0, 0, kCfg, R"({"ph":"idle","s":[0,0],"pl":[],"msg":"waiting"})", 0, true},
    {"idle_players", 0, 0, kCfg, R"({"ph":"idle","s":[0,0],)" TWO R"(,"msg":"waiting"})", 0, true},
    {"idle_de", 0, 0, kCfgDe, R"({"ph":"idle","s":[0,0],"pl":[{"n":"Jürgen","col":"#e4572e","img":null}],"msg":"waiting"})", 0, true},
    {"pregame", 0, 0, kCfg, R"({"ph":"pregame","s":[0,0],)" TWO R"(,"clk":{"left_ms":5000,"run":true},"msg":"kickoff_in"})", 1200, true},
    {"playing", 0, 0, kCfg, R"({"ph":"playing","s":[3,2],)" TWO R"(})", 0, true},
    {"playing_long_names", 0, 0, kCfg, R"({"ph":"playing","s":[10,9],)" LONG R"(})", 0, true},
    {"playing_long_names_turn", 0, 0, kCfg, R"({"ph":"playing","s":[10,9],)" LONG R"(})", 3000, true},
    {"playing_own_score", 0, 0, kCfgOwn, R"({"ph":"playing","s":[3,2],)" TWO R"(})", 0, true},
    {"playing_clock", 0, 0, kCfg, R"({"ph":"playing","s":[1,0],)" TWO R"(,"clk":{"left_ms":185000,"run":true}})", 4500, true},
    {"paused", 0, 0, kCfg, R"({"ph":"paused","s":[3,2],)" TWO R"(,"msg":"paused"})", 0, true},
    {"paused_turn", 0, 0, kCfg, R"({"ph":"paused","s":[3,2],)" TWO R"(,"msg":"paused"})", 3000, true},
    {"golden_goal", 0, 0, kCfg, R"({"ph":"playing","s":[4,4],)" TWO R"(,"msg":"golden_goal"})", 0, true},
    {"unknown_coin", 0, 0, kCfgDe, R"({"ph":"pregame","s":[0,0],"pl":[{"n":"?","col":"#808080","img":null}],"msg":"unknown_coin"})", 0, true},
    {"finished_winner", 0, 0, kCfg, R"({"ph":"finished","s":[5,3],)" TWO R"(,"msg":"winner"})", 0, true},
    {"finished_loser", 0, 0, kCfg, R"({"ph":"finished","s":[3,5],)" TWO R"(})", 0, true},
    {"draw", 0, 0, kCfg, R"({"ph":"finished","s":[2,2],)" TWO R"(,"msg":"draw"})", 0, true},
    {"no_server", 0, 0, kCfgDe, nullptr, 0, false},
    {"look_smooth", 0, 0, kCfgSmooth, R"({"ph":"playing","s":[3,2],)" TWO R"(,"msg":"golden_goal"})", 0, true},
    {"look_smooth_idle", 0, 0, kCfgSmooth, R"({"ph":"idle","s":[0,0],)" TWO R"(,"msg":"waiting"})", 0, true},
    {"look_swapped_lines", 0, 0, kCfgSwapped, R"({"ph":"paused","s":[3,2],)" TWO R"(,"clk":{"left_ms":185000,"run":false},"msg":"paused"})", 0, true},
    {"look_plain_alerts", 0, 0, kCfgPlain, R"({"ph":"paused","s":[3,2],)" TWO R"(,"msg":"paused"})", 3000, true},
    {"look_names_turns", 0, 0, kCfgTurns, R"({"ph":"playing","s":[3,2],)" TWO R"(})", 5000, true},
    {"look_bullet", 0, 0, kCfgSep, R"({"ph":"playing","s":[3,2],)" TWO R"(})", 0, true},
    {"look_no_lines", 0, 0, kCfgEmpty, R"({"ph":"playing","s":[3,2],)" TWO R"(,"msg":"paused"})", 0, true},
};

static const int kSizes[][2] = {{128, 64}, {128, 32}};

static std::string readFile(const std::string& path) {
	std::ifstream f(path, std::ios::binary);
	return std::string(std::istreambuf_iterator<char>(f), {});
}

static void test_snapshots() {
	bool update = getenv("KD_UPDATE_SNAPSHOTS") != nullptr;
	int failed = 0;
	for (auto& size : kSizes) {
		for (const Case& tc : kCases) {
			MonoCanvas canvas(size[0], size[1]);
			Display d(canvas);
			JsonDocument cfg;
			deserializeJson(cfg, tc.cfg);
			d.config(cfg.as<JsonObjectConst>());
			if (tc.state) {
				JsonDocument st;
				TEST_ASSERT_EQUAL_MESSAGE(DeserializationError::Ok, deserializeJson(st, tc.state).code(), tc.name);
				d.state(st.as<JsonObjectConst>(), 0);
			}
			d.setConnected(tc.connected, tc.now);
			d.render(tc.now);
			std::vector<uint8_t> png = encodePNG(canvas);
			char path[256];
			snprintf(path, sizeof path, "%s/mono_%dx%d_%s.png", snapshotDir().c_str(), size[0], size[1], tc.name);
			std::string want = readFile(path);
			std::string got(png.begin(), png.end());
			if (update) {
				if (want != got) std::ofstream(path, std::ios::binary) << got;
			} else if (want != got) {
				printf("snapshot differs: %s\n", path);
				failed++;
			}
		}
	}
	TEST_ASSERT_EQUAL_MESSAGE(0, failed, "snapshots differ (KD_UPDATE_SNAPSHOTS=1 after an intended change)");
}

int main() {
	UNITY_BEGIN();
	RUN_TEST(test_utf8_and_fit);
	RUN_TEST(test_fonts_fit);
	RUN_TEST(test_snapshots);
	return UNITY_END();
}

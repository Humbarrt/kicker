// Display core tests (spec 12 §6): text handling, and snapshots – chosen states rendered to PNG
// and compared byte for byte with test/test_display/snapshots/*.png. After an intended change:
// KD_UPDATE_SNAPSHOTS=1 rewrites them, so the change shows up in review.
#include <ArduinoJson.h>
#include <unity.h>

#include <stdio.h>
#include <stdlib.h>

#include <chrono>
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

static const char* kCfgNever = R"({"team":{"name":"Red Devils","col":"#c0392b"},"look":{"abbrev":"never"}})";
static const char* kCfgFit = R"({"team":{"name":"Red Devils","col":"#c0392b"},"look":{"abbrev":"fit"}})";
#define WORDS R"("pl":[{"n":"Anna Peterson","col":"#e4572e","img":null},{"n":"J\u00fcrgen \u00d6lmann","col":"#29335c","img":null}])"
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
    {"names_short", 0, 0, kCfg, R"({"ph":"playing","s":[1,0],)" WORDS R"(})", 0, true},
    {"names_fit", 0, 0, kCfgFit, R"({"ph":"playing","s":[1,0],)" WORDS R"(})", 0, true},
    {"names_never", 0, 0, kCfgNever, R"({"ph":"playing","s":[1,0],)" WORDS R"(})", 0, true},
    {"playing_two_digits", 0, 0, kCfg, R"({"ph":"playing","s":[10,3],)" TWO R"(,"clk":{"left_ms":65000,"run":false}})", 0, true},
    {"playing_two_digits_opp", 0, 0, kCfg, R"({"ph":"playing","s":[3,10],)" TWO R"(,"clk":{"left_ms":605000,"run":false}})", 0, true},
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

// compares the canvas with its snapshot (or rewrites it); false = differs
static bool snapshot(MonoCanvas& canvas, const char* name) {
	std::vector<uint8_t> png = encodePNG(canvas);
	char path[256];
	snprintf(path, sizeof path, "%s/mono_%dx%d_%s.png", snapshotDir().c_str(), canvas.width(), canvas.height(), name);
	std::string want = readFile(path);
	std::string got(png.begin(), png.end());
	if (want == got) return true;
	if (getenv("KD_UPDATE_SNAPSHOTS")) {
		std::ofstream(path, std::ios::binary) << got;
		return true;
	}
	printf("snapshot differs: %s\n", path);
	return false;
}

static void applyState(Display& d, const char* json, uint32_t now) {
	JsonDocument st;
	TEST_ASSERT_EQUAL_MESSAGE(DeserializationError::Ok, deserializeJson(st, json).code(), json);
	d.state(st.as<JsonObjectConst>(), now);
}

static void configure(Display& d, const char* json) {
	JsonDocument cfg;
	deserializeJson(cfg, json);
	d.config(cfg.as<JsonObjectConst>());
}

static void test_snapshots() {
	int failed = 0;
	for (auto& size : kSizes) {
		for (const Case& tc : kCases) {
			MonoCanvas canvas(size[0], size[1]);
			Display d(canvas);
			configure(d, tc.cfg);
			if (tc.state) applyState(d, tc.state, 0);
			d.setConnected(tc.connected, tc.now);
			d.render(tc.now);
			if (!snapshot(canvas, tc.name)) failed++;
		}
	}
	TEST_ASSERT_EQUAL_MESSAGE(0, failed, "snapshots differ (KD_UPDATE_SNAPSHOTS=1 after an intended change)");
}

// --- animations ---------------------------------------------------------------------------------

static void test_anims() {
	MonoCanvas canvas(128, 64);
	Display d(canvas);
	configure(d, kCfg);
	applyState(d, R"({"ph":"playing","s":[2,1],)" TWO R"(})", 1000);
	TEST_ASSERT_FALSE(d.anim("fireworks", 2000));
	TEST_ASSERT_FALSE(d.animating(2000));
	for (int i = 0; i < Display::kAnimCount; i++) TEST_ASSERT_TRUE(Display::variants(Display::kAnims[i]) > 0);

	// a variant never comes twice in a row
	int last = -1;
	for (int i = 0; i < 20; i++) {
		TEST_ASSERT_TRUE(d.anim("goal_for", 3000));
		TEST_ASSERT_NOT_EQUAL(last, d.animVariant());
		last = d.animVariant();
	}
	// the animation ends after its length; the state that came meanwhile shows then
	d.anim("goal_for", 10000, 0);
	applyState(d, R"({"ph":"playing","s":[3,1],)" TWO R"(})", 10010);
	TEST_ASSERT_TRUE(d.animating(10000 + Display::duration("goal_for", 0) - 1));
	TEST_ASSERT_FALSE(d.animating(10000 + Display::duration("goal_for", 0)));
	d.render(20000);
	MonoCanvas plain(128, 64);
	Display p(plain);
	configure(p, kCfg);
	applyState(p, R"({"ph":"playing","s":[3,1],)" TWO R"(})", 0);
	p.render(20000);
	TEST_ASSERT_EQUAL_MEMORY(plain.buffer(), canvas.buffer(), plain.bufferSize());

	// sleep plays, then the screen is dark; wake plays
	d.setAsleep(true, 30000);
	TEST_ASSERT_EQUAL_STRING("sleep", d.animName().c_str());
	d.render(32000); // after the longest sleep variant
	for (int i = 0; i < canvas.bufferSize(); i++) TEST_ASSERT_EQUAL_UINT8(0, canvas.buffer()[i]);
	d.setAsleep(false, 40000);
	TEST_ASSERT_EQUAL_STRING("wake", d.animName().c_str());
}

// two displays (different random state) that get the same picks play the same variants
static void test_anim_pick() {
	MonoCanvas c1(128, 64), c2(128, 32);
	Display a(c1), b(c2);
	a.seed(1);
	b.seed(99);
	for (uint32_t pick = 1; pick < 30; pick++) {
		TEST_ASSERT_TRUE(a.animPick("goal_for", pick * 1000, pick));
		TEST_ASSERT_TRUE(b.animPick("goal_for", pick * 1000, pick));
		TEST_ASSERT_EQUAL(a.animVariant(), b.animVariant());
	}
	TEST_ASSERT_FALSE(a.animPick("fireworks", 50000, 3));
	// the module's sleep starts a random variant; the server's pick a moment later switches it
	a.setAsleep(true, 60000);
	b.setAsleep(true, 60000);
	a.animPick("sleep", 60100, 5);
	b.animPick("sleep", 60100, 5);
	TEST_ASSERT_EQUAL(a.animVariant(), b.animVariant());
	TEST_ASSERT_TRUE(a.animating(60100 + Display::duration("sleep", a.animVariant()) - 200)); // kept its start
	// the pick first, then the module's wake: no restart with another variant
	a.animPick("wake", 70000, 6);
	a.setAsleep(false, 70050);
	TEST_ASSERT_EQUAL_STRING("wake", a.animName().c_str());
	TEST_ASSERT_FALSE(a.asleep());
}

// the state before and after each animation, as the server sends them
struct AnimCase {
	const char* name;
	const char* before;
	const char* after; // nullptr: no change
};
static const AnimCase kAnimCases[] = {
    {"goal_for", R"({"ph":"playing","s":[2,1],)" TWO R"(})", R"({"ph":"playing","s":[3,1],)" TWO R"(})"},
    {"goal_against", R"({"ph":"playing","s":[2,1],)" TWO R"(})", R"({"ph":"playing","s":[2,2],)" TWO R"(})"},
    {"golden_goal", R"({"ph":"playing","s":[4,4],)" TWO R"(})", R"({"ph":"playing","s":[4,4],)" TWO R"(,"msg":"golden_goal"})"},
    {"win", R"({"ph":"playing","s":[4,3],)" TWO R"(})", R"({"ph":"finished","s":[5,3],)" TWO R"(,"msg":"winner"})"},
    {"lose", R"({"ph":"playing","s":[3,4],)" TWO R"(})", R"({"ph":"finished","s":[3,5],)" TWO R"(})"},
    {"draw", R"({"ph":"playing","s":[2,2],)" TWO R"(})", R"({"ph":"finished","s":[2,2],)" TWO R"(,"msg":"draw"})"},
    {"shutout_win", R"({"ph":"playing","s":[4,0],)" TWO R"(})", R"({"ph":"finished","s":[5,0],)" TWO R"(,"msg":"winner"})"},
    {"shutout_lose", R"({"ph":"playing","s":[0,4],)" TWO R"(})", R"({"ph":"finished","s":[0,5],)" TWO R"(})"},
    {"kickoff", R"({"ph":"pregame","s":[0,0],)" TWO R"(})", R"({"ph":"playing","s":[0,0],)" TWO R"(})"},
    {"wake", R"({"ph":"playing","s":[3,2],)" TWO R"(})", nullptr},
    {"sleep", R"({"ph":"playing","s":[3,2],)" TWO R"(})", nullptr},
    {"comeback", R"({"ph":"playing","s":[1,2],)" TWO R"(})", R"({"ph":"playing","s":[2,2],)" TWO R"(})"},
};
static const int kFrames[] = {15, 45, 75}; // percent of the animation

// plays a case on d: the state before, the animation, the state after (like the server)
static void play(Display& d, const AnimCase& ac, int variant, uint32_t at) {
	d.seed(42);
	applyState(d, ac.before, 0);
	d.anim(ac.name, at, variant);
	if (ac.after) applyState(d, ac.after, at + 5);
}

static void test_anim_snapshots() {
	int failed = 0;
	for (auto& size : kSizes)
		for (const AnimCase& ac : kAnimCases)
			for (int v = 0; v < Display::variants(ac.name); v++)
				for (int pct : kFrames) {
					MonoCanvas canvas(size[0], size[1]);
					Display d(canvas);
					configure(d, kCfg);
					play(d, ac, v, 1000);
					d.render(1000 + Display::duration(ac.name, v) * pct / 100);
					char name[64];
					snprintf(name, sizeof name, "anim_%s_%d_%02d", ac.name, v, pct);
					if (!snapshot(canvas, name)) failed++;
				}
	TEST_ASSERT_EQUAL_MESSAGE(0, failed, "snapshots differ (KD_UPDATE_SNAPSHOTS=1 after an intended change)");
}

// the worst frame of every animation (spec 12 §8: under 33 ms on the RP2350, §6)
static void test_anim_bench() {
	struct Size {
		int w, h;
		bool mono;
	} sizes[] = {{128, 64, true}, {128, 32, true}, {320, 240, false}};
	for (const Size& sz : sizes) {
		double worstAll = 0;
		const char* worstName = "";
		for (const AnimCase& ac : kAnimCases)
			for (int v = 0; v < Display::variants(ac.name); v++) {
				MonoCanvas mono(sz.w, sz.h);
				Rgb565Canvas color(sz.w, sz.h);
				Canvas& c = sz.mono ? (Canvas&)mono : (Canvas&)color;
				Display d(c);
				configure(d, kCfg);
				play(d, ac, v, 1000);
				for (uint32_t t = 0; t < 2 * Display::duration(ac.name, v); t += 33) { // twice: the first run warms up
					if (t == Display::duration(ac.name, v)) play(d, ac, v, 1000 + t);
					double ms = 1e9; // the best of 3: the machine's own hiccups don't count
					for (int r = 0; r < 3; r++) {
						auto t0 = std::chrono::steady_clock::now();
						d.render(1000 + t);
						double m = std::chrono::duration<double, std::milli>(std::chrono::steady_clock::now() - t0).count();
						if (m < ms) ms = m;
					}
					if (t >= Display::duration(ac.name, v) && ms > worstAll) worstAll = ms, worstName = ac.name;
					if (getenv("KD_BENCH_ALL") && t >= Display::duration(ac.name, v) && ms > 1)
						printf("  %s/%d at %u ms: %.2f ms\n", ac.name, v, (unsigned)(t - Display::duration(ac.name, v)), ms);
				}
			}
		printf("bench %dx%d %s: worst frame %.2f ms (%s)\n", sz.w, sz.h, sz.mono ? "mono" : "rgb565", worstAll, worstName);
	}
}

int main() {
	UNITY_BEGIN();
	RUN_TEST(test_utf8_and_fit);
	RUN_TEST(test_fonts_fit);
	RUN_TEST(test_snapshots);
	RUN_TEST(test_anims);
	RUN_TEST(test_anim_pick);
	RUN_TEST(test_anim_snapshots);
	RUN_TEST(test_anim_bench);
	return UNITY_END();
}

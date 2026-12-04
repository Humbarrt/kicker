// The display core for the browser (spec 12 §2): a few C functions around kd::Display, built to
// WebAssembly by tools/build-wasm.sh (web/static/display/kicker-display.wasm). The simulator
// panel and the display lab draw with it, so the browser shows exactly what a screen shows.
//
// Strings go in through kd_in() (a buffer of KD_IN bytes) and out through kd_out(); a frame is
// RGBA (w × h × 4) at kd_pixels(h).
#include <ArduinoJson.h>

#include <string.h>

#include "Display.h"
#include "Text.h"

#define EXPORT extern "C" __attribute__((visibility("default")))

using namespace kd;

namespace {

const int KD_IN = 64 * 1024;
char in_[KD_IN + 1];
char out_[256];

struct Screen {
	Canvas* canvas;
	Display* display;
	uint8_t* rgba;
};

std::string input(int len) {
	if (len < 0) len = 0;
	if (len > KD_IN) len = KD_IN;
	return std::string(in_, (size_t)len);
}

bool parse(int len, JsonDocument& doc) { return !deserializeJson(doc, in_, (size_t)(len < KD_IN ? len : KD_IN)); }

} // namespace

EXPORT char* kd_in() { return in_; }
EXPORT int kd_in_size() { return KD_IN; }
EXPORT char* kd_out() { return out_; }

EXPORT Screen* kd_new(int w, int h, int mono) {
	if (w < 8 || h < 8 || w > 2048 || h > 2048) return nullptr;
	Screen* s = new Screen;
	s->canvas = mono ? (Canvas*)new MonoCanvas(w, h) : (Canvas*)new Rgb565Canvas(w, h);
	s->display = new Display(*s->canvas);
	s->rgba = new uint8_t[(size_t)w * h * 4];
	return s;
}

EXPORT void kd_free(Screen* s) {
	if (!s) return;
	delete s->display;
	delete s->canvas;
	delete[] s->rgba;
	delete s;
}

// a cfg / state as JSON in kd_in(); 0 = not JSON
EXPORT int kd_config(Screen* s, int len) {
	JsonDocument doc;
	if (!parse(len, doc)) return 0;
	s->display->config(doc.as<JsonObjectConst>());
	return 1;
}

EXPORT int kd_state(Screen* s, int len, uint32_t now) {
	JsonDocument doc;
	if (!parse(len, doc)) return 0;
	s->display->state(doc.as<JsonObjectConst>(), now);
	return 1;
}

// an animation by name (in kd_in()); variant -1 = picked at random. 0 = unknown name
EXPORT int kd_anim(Screen* s, int len, uint32_t now, int variant) {
	std::string name = input(len);
	return variant < 0 ? s->display->anim(name, now) : s->display->anim(name, now, variant);
}

// an anim command with a pick (the same variant as the other displays)
EXPORT int kd_anim_pick(Screen* s, int len, uint32_t now, uint32_t pick) {
	return s->display->animPick(input(len), now, pick);
}

EXPORT int kd_animating(Screen* s, uint32_t now) { return s->display->animating(now); }
EXPORT void kd_connected(Screen* s, int connected, uint32_t now) { s->display->setConnected(connected, now); }
EXPORT void kd_asleep(Screen* s, int asleep, uint32_t now) { s->display->setAsleep(asleep, now); }
EXPORT void kd_seed(Screen* s, uint32_t seed) { s->display->seed(seed); }

// whether a text (in kd_in()) shows in full with this screen's look
EXPORT int kd_text_fits(Screen* s, int len) { return s->display->textFits(input(len)); }

// draws the frame for `now`; returns the RGBA pixels
EXPORT uint8_t* kd_render(Screen* s, uint32_t now) {
	s->display->render(now);
	Canvas& c = *s->canvas;
	uint8_t* p = s->rgba;
	for (int y = 0; y < c.height(); y++)
		for (int x = 0; x < c.width(); x++) {
			Color col = c.get(x, y);
			*p++ = col.r, *p++ = col.g, *p++ = col.b, *p++ = 255;
		}
	return s->rgba;
}

// the animations (p.anims): count, name i (into kd_out()), variants and length of a name in kd_in()
EXPORT int kd_anim_count() { return Display::kAnimCount; }
EXPORT int kd_anim_name(int i) {
	if (i < 0 || i >= Display::kAnimCount) return 0;
	strncpy(out_, Display::kAnims[i], sizeof out_ - 1);
	return (int)strlen(out_);
}
EXPORT int kd_anim_variants(int len) { return Display::variants(input(len)); }
EXPORT uint32_t kd_anim_duration(int len, int variant) { return Display::duration(input(len), variant); }

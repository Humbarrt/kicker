// Side display module (spec 12 §5, display@1): one screen above a goal. Core 0 speaks the protocol,
// core 1 draws with the display core (KickerDisplay) and pushes the frames to the screen, so a slow
// screen bus never holds up the protocol. The last config (texts, side, look) is kept in flash, so
// after a power cut "no server" shows in the right language.
//
// The screen and its pins: platformio.ini / src/Config.h. Wiring of the reference build:
//   128×64 OLED (SSD1306, I²C): VCC → 3V3, GND → GND, SDA → GP4, SCL → GP5 (most boards have
//   their own pull-ups; 1 MHz works on short wires, else -D KD_I2C_HZ=400000)
//   ST7789 (RP2350, SPI): SCK → GP2, SDA/MOSI → GP3, CS → GP5, DC → GP6, RES → GP7, BLK → GP8
#include <Arduino.h>
#include <KickerModule.h>
#include <LittleFS.h>
#include <pico/mutex.h>

#include "Config.h"
#include "Display.h"
#include "Screen.h"

#ifndef BOARD_NAME
#define BOARD_NAME "unknown"
#endif

KickerModule km(KM_MANIFEST, KM_VERSION, BOARD_NAME);

namespace {

auto_init_mutex(lock); // guards the display core: core 0 feeds it, core 1 draws it

#if KD_MONO
kd::MonoCanvas canvas(KD_W, KD_H);
#else
kd::Rgb565Canvas canvas(KD_W, KD_H);
#endif
kd::Display display(canvas);
Screen* screen = makeScreen(); // no hardware yet: begin() on core 1
volatile bool screenMissing = false;

const char* kConfigFile = "/display.json";
const uint32_t kSaveAfterMs = 2000;  // the config is written once it stays the same this long
const uint32_t kNoServerMs = 10000;  // after boot without a server: "no server" (spec 12 §4.2)
const uint32_t kFrameMs = 33;

JsonDocument stored;      // the config as the server sent it, merged (core 0 only)
uint32_t changedAt = 0;   // when it changed; 0 = saved
volatile uint32_t identifyUntil = 0;
volatile bool everReady = false;

struct Lock {
	Lock() { mutex_enter_blocking(&lock); }
	~Lock() { mutex_exit(&lock); }
};

void loadConfig() {
	File f = LittleFS.open(kConfigFile, "r");
	if (!f) return;
	if (deserializeJson(stored, f)) stored.clear();
	f.close();
	Lock l;
	display.config(stored.as<JsonObjectConst>());
}

void saveConfig() {
	File f = LittleFS.open(kConfigFile, "w");
	if (!f) return;
	serializeJson(stored, f);
	f.close();
}

// display@1 (spec 01 §10)
class Side : public kicker::Capability {
public:
	Side() : Capability("screen", "display", 1) {}

	bool writeParams(JsonObject p) override {
		p["w"] = KD_W;
		p["h"] = KD_H;
		p["shape"] = "rect";
		p["px"] = KD_MONO ? "mono" : "rgb565";
		p["img"] = 0; // pictures come with the color layouts
		JsonArray a = p["anims"].to<JsonArray>();
		for (int i = 0; i < kd::Display::kAnimCount; i++) a.add(kd::Display::kAnims[i]);
		return true;
	}

	kicker::Result onConfig(JsonObjectConst d) override {
		{
			Lock l;
			display.config(d);
		}
		for (JsonPairConst kv : d) stored[kv.key()] = kv.value(); // a partial config: merged by key
		changedAt = millis() | 1;
		return kicker::Result::ok();
	}

	kicker::Result onCommand(const char* name, JsonObjectConst args) override {
		uint32_t now = millis();
		if (strcmp(name, "state") == 0) {
			Lock l;
			display.state(args, now);
			return kicker::Result::ok();
		}
		if (strcmp(name, "anim") == 0) {
			const char* a = args["name"] | "";
			uint32_t pick = args["pick"] | 0u; // the same variant as the other displays
			Lock l;
			if (!(pick ? display.animPick(a, now, pick) : display.anim(a, now)))
				return kicker::Result::fail(kicker::nack::BadArgs, "unknown animation");
			return kicker::Result::ok();
		}
		if (strcmp(name, "brightness") == 0) {
			int v = args["v"] | -1;
			if (v < 0 || v > 100) return kicker::Result::fail(kicker::nack::BadArgs);
			Lock l;
			screen->brightness(uint8_t(v));
			return kicker::Result::ok();
		}
		return kicker::Result::fail(kicker::nack::UnknownCommand); // img, img_end: announced img 0
	}

	// after every ready: the screen's health (it can't be seen from the server otherwise)
	void onSync() override {
		if (screenMissing)
			status("fault", "the screen doesn't answer: check the wiring and the I2C address");
		else
			status("ok");
	}
} side;

void setConnected(bool c) {
	Lock l;
	display.setConnected(c, millis());
}

} // namespace

// --- core 0: the protocol ------------------------------------------------------------------------

void setup() {
	Serial.begin(115200);
	LittleFS.begin();
	loadConfig();
	km.add(side);
	km.onReady([](bool) {
		everReady = true;
		setConnected(true);
	});
	km.onOrphaned([](bool gone) { setConnected(!gone); });
	km.onSleep([] {
		Lock l;
		display.setAsleep(true, millis());
	});
	km.onWake([] {
		Lock l;
		screen->power(true);
		display.setAsleep(false, millis());
	});
	km.onIdentify([](uint16_t s) { identifyUntil = millis() + s * 1000u; });
	km.begin(Serial);
}

void loop() {
	km.loop();
	if (changedAt && millis() - changedAt > kSaveAfterMs) {
		changedAt = 0;
		saveConfig();
	}
	if (!everReady && millis() > kNoServerMs && display.connected()) setConnected(false);
}

// --- core 1: drawing -----------------------------------------------------------------------------

void setup1() {
	screenMissing = !screen->begin();
}

void loop1() {
	static uint32_t next = 0;
	static bool off = false;
	uint32_t now = millis();
	if (int32_t(now - next) < 0) {
		delay(1);
		return;
	}
	next = now + kFrameMs;
	Lock l;
	bool dark = display.asleep() && !display.animating(now);
	if (dark) { // asleep, and the sleep animation is over: the panel goes off
		if (!off) screen->power(false);
		off = true;
		return;
	}
	if (off) screen->power(true);
	off = false;
	display.render(now);
	if (int32_t(identifyUntil - now) > 0 && (now / 250) % 2) canvas.invert(0, 0, KD_W, KD_H);
	screen->push(canvas);
}

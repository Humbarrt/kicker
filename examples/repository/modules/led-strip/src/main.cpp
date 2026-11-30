// LED strip – the example module of docs/repositories.md.
//
// A 12 V RGB LED strip on three logic-level MOSFETs (one per color), driven with PWM. Its
// capability is its own, example.kicker/led_strip@1 (schema in capabilities/), so the kicker shows
// it in a device panel: settings (brightness, mirror, goal effect) and the commands `color` and
// `off`. Like every third-party capability it isn't used in games yet (no plugins, spec 11 §1).
//
// Wiring (fixed in this firmware): GP2 red, GP3 green, GP4 blue → the MOSFETs' gates.
#include <Arduino.h>
#include <KickerModule.h>

#ifndef BOARD_NAME  // set by the Arduino core, e.g. "waveshare_rp2040_zero"
#define BOARD_NAME "unknown"
#endif

using kicker::Result;
namespace nack = kicker::nack;

class LedStrip : public kicker::Capability {
 public:
  LedStrip(const char* instance, uint8_t red, uint8_t green, uint8_t blue, uint16_t leds)
      : Capability(instance, "example.kicker/led_strip", 1), pins_{red, green, blue}, leds_(leds) {}

  // announce: p:{leds}
  bool writeParams(JsonObject p) override {
    p["leds"] = leds_;
    return true;
  }

  // Settings from the device panel (partial: only the keys present change).
  Result onConfig(JsonObjectConst d) override {
    if (!d["brightness"].isNull()) {
      int v = d["brightness"] | -1;
      if (v < 0 || v > 100) return Result::fail(nack::BadArgs, "brightness is 0..100");
      brightness_ = uint8_t(v);
    }
    if (!d["mirror"].isNull()) mirror_ = d["mirror"] | false;  // kept for a plugin; one strip has no sides
    if (!d["effect"].isNull()) {
      const char* e = d["effect"] | "";
      if (strcmp(e, "solid") && strcmp(e, "pulse") && strcmp(e, "rainbow")) return Result::fail(nack::BadArgs, "effect is solid, pulse or rainbow");
      strncpy(effect_, e, sizeof(effect_) - 1);
    }
    startFade(0);
    return Result::ok();
  }

  Result onCommand(const char* name, JsonObjectConst args) override {
    if (strcmp(name, "color") == 0) {
      uint8_t rgb[3];
      const char* col = args["col"] | "";
      if (!parseColor(col, rgb)) return Result::fail(nack::BadArgs, "colors are #rrggbb");
      memcpy(color_, rgb, 3);
      on_ = true;
      startFade(args["fade_ms"] | 0);
      snprintf(msg_, sizeof(msg_), "color %s", col);
      status("ok", msg_);
      emit("changed", [&](JsonObject d) { d["col"] = col; });
      return Result::ok();
    }
    if (strcmp(name, "off") == 0) {
      on_ = false;
      startFade(0);
      status("ok", "off");
      return Result::ok();
    }
    return Result::fail(nack::UnknownCommand);
  }

  void begin() override {
    for (uint8_t p : pins_) {
      pinMode(p, OUTPUT);
      analogWrite(p, 0);
    }
  }

  // Fades towards the target without blocking the protocol.
  void update() override {
    uint32_t now = millis();
    uint32_t elapsed = now - fadeStart_;
    for (int i = 0; i < 3; i++) {
      int target = on_ ? color_[i] * brightness_ / 100 : 0;
      int v = (fadeMs_ == 0 || elapsed >= fadeMs_) ? target : from_[i] + (target - from_[i]) * int(elapsed) / int(fadeMs_);
      if (v != level_[i]) {
        level_[i] = v;
        analogWrite(pins_[i], v);
      }
    }
  }

 private:
  static bool parseColor(const char* s, uint8_t rgb[3]) {
    if (!s || s[0] != '#' || strlen(s) != 7) return false;
    for (int i = 1; i < 7; i++) {
      if (!isxdigit(uint8_t(s[i]))) return false;
    }
    unsigned long v = strtoul(s + 1, nullptr, 16);
    rgb[0] = uint8_t(v >> 16);
    rgb[1] = uint8_t(v >> 8);
    rgb[2] = uint8_t(v);
    return true;
  }

  void startFade(uint32_t ms) {
    for (int i = 0; i < 3; i++) from_[i] = level_[i];
    fadeStart_ = millis();
    fadeMs_ = ms > 5000 ? 5000 : ms;
  }

  uint8_t pins_[3];
  uint16_t leds_;
  uint8_t color_[3] = {255, 255, 255};
  uint8_t brightness_ = 100;
  bool on_ = false;
  bool mirror_ = false;
  char effect_[8] = "solid";
  int level_[3] = {0, 0, 0};
  int from_[3] = {0, 0, 0};
  uint32_t fadeStart_ = 0;
  uint32_t fadeMs_ = 0;
  char msg_[24] = {0};
};

// KM_MANIFEST and KM_VERSION come from platformio.ini ([kicker]).
KickerModule km(KM_MANIFEST, KM_VERSION, BOARD_NAME);
LedStrip strip("strip", 2, 3, 4, 60);

void setup() {
  Serial.begin(115200);
  km.add(strip);
  km.begin(Serial);
}

void loop() {
  km.loop();
}

#pragma once
// The generic firmware's wiring (spec 11 §6): which component is on which pins. Set in the
// kicker's modules page, checked here, stored in the module's flash, and turned into
// capabilities at boot. Plain C++ (storage behind WiringStore), so it is tested on the PC.
#include "Core.h"
#include "WiringTypes.h"

#ifndef KM_MAX_WIRING_JSON
#define KM_MAX_WIRING_JSON 1024  // the stored wiring as JSON (spec 11 §6: under 1 KB)
#endif

namespace kicker {

// What a component does on this firmware.
struct ComponentImpl {
  const ComponentSpec* spec;
  // Checks the options ({} if none were given): nullptr if fine, else why (nack bad_option).
  const char* (*check)(JsonObjectConst options);
  // Makes the capability for one wired instance (lives until the next reboot). gpios are in the
  // order of spec->pins.
  Capability* (*make)(const char* instance, const uint8_t* gpios, JsonObjectConst options);
};

// Where the wiring is kept: a few hundred bytes of JSON that survive reboots and updates.
class WiringStore {
 public:
  virtual ~WiringStore() {}
  // Copies the stored wiring into buf; returns its length, 0 if there is none.
  virtual size_t load(char* buf, size_t cap) = 0;
  virtual bool save(const char* data, size_t len) = 0;
};

class Wiring : public WiringHandler {
 public:
  static const uint8_t kMaxEntries = KM_MAX_CAPS;
  static const uint8_t kMaxName = 16;  // instance names: a-z, 0-9, _; starting with a letter

  // board may be nullptr (unknown board): no pins, so nothing can be wired.
  Wiring(const ComponentImpl* impls, uint8_t implCount, const Board* board, WiringStore& store)
      : impls_(impls), implCount_(implCount), board_(board), store_(store) {}

  // Loads the stored wiring and adds a capability per entry to core. Call before core.begin().
  // Returns the number of capabilities; a stored wiring that no longer fits (e.g. a component
  // this firmware doesn't have) adds none – see loadError().
  uint8_t begin(Core& core);
  // Why the stored wiring wasn't used ("" = it was, or there is none).
  const char* loadError() const { return loadError_; }

  // Checks a wiring ({"c": [...]}). On failure the result's message says what is wrong.
  Result check(JsonObjectConst d);

  // WiringHandler
  void report(JsonObject d) override;
  Result apply(JsonObjectConst d) override;

 private:
  const ComponentImpl* impl(const char* type) const;
  const BoardPin* boardPin(uint8_t gpio) const;
  Result fail(const char* code, const char* fmt, ...);

  const ComponentImpl* impls_;
  uint8_t implCount_;
  const Board* board_;
  WiringStore& store_;

  char json_[KM_MAX_WIRING_JSON] = {0};  // the stored wiring
  size_t len_ = 0;
  char names_[kMaxEntries][kMaxName + 1] = {};  // instance names of the made capabilities
  char why_[120] = {0};
  char loadError_[120] = {0};
};

}  // namespace kicker

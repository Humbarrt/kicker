#pragma once
// The generic firmware (spec 11 §6): one prebuilt firmware per board, wired in the kicker's
// modules page instead of in code. Arduino only (pins, flash).
//
//   KickerModule km(KM_MANIFEST, KM_VERSION, BOARD_NAME);
//   GenericModule generic(km, BOARD_NAME);
//   void setup() { Serial.begin(115200); generic.begin(); km.begin(Serial); }
//   void loop()  { km.loop(); }
#ifdef ARDUINO
#include <Arduino.h>

#include "Wiring.h"

class KickerModule;

namespace kicker {

// Keeps the wiring in the flash sector the Arduino EEPROM library emulates. A UF2 update only
// writes the blocks of its image, so the wiring survives firmware updates.
class EepromWiringStore : public WiringStore {
 public:
  size_t load(char* buf, size_t cap) override;
  bool save(const char* data, size_t len) override;
};

class GenericModule {
 public:
  // board: the board id as announced in hw (BOARD_NAME), to find its usable pins.
  GenericModule(KickerModule& km, const char* board);

  // Loads the wiring and adds its capabilities. Call in setup() before km.begin().
  void begin();

  // The board's pins (nullptr if this firmware doesn't know the board: nothing can be wired).
  const Board* board() const { return board_; }
  Wiring& wiring() { return wiring_; }

 private:
  static void onReady(bool adopted);
  static GenericModule* instance_;

  KickerModule& km_;
  const char* boardName_;
  const Board* board_;
  EepromWiringStore store_;
  Wiring wiring_;
};

// The components this firmware can be wired with (Components.cpp).
extern const ComponentImpl kGenericComponents[];
extern const uint8_t kGenericComponentCount;

}  // namespace kicker
#endif  // ARDUINO

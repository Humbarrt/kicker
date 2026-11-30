// Generic module (spec 11 §6): the same firmware on every board of a kind. It starts without
// capabilities ("Not wired yet" on the modules page); once the wiring is set there, it stores it,
// restarts and announces a capability per wired component.
#include <Arduino.h>
#include <KickerModule.h>

#ifndef BOARD_NAME  // set by the Arduino core, e.g. "rpipicow"
#define BOARD_NAME "unknown"
#endif

// KM_MANIFEST and KM_VERSION come from platformio.ini ([kicker]).
KickerModule km(KM_MANIFEST, KM_VERSION, BOARD_NAME);
GenericModule generic(km, BOARD_NAME);

void setup() {
  Serial.begin(115200);
  generic.begin();  // the stored wiring → capabilities, before the first announce
  km.begin(Serial);
}

void loop() {
  km.loop();
}

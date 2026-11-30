#pragma once
// Types of the generic firmware's wiring (spec 11 §6): which pins a board offers and which pins a
// component needs. The tables for the real boards and components are generated from
// firmware/boards.json and firmware/components.json into Generated.h.
#include <stdint.h>

namespace kicker {

// What a pin can be used as (bit mask).
enum PinKind : uint8_t { PinInput = 1, PinOutput = 2, PinPwm = 4, PinAnalog = 8 };

// A usable pin of a board.
struct BoardPin {
  uint8_t gpio;
  uint8_t kinds;  // PinKind bits
  const char* label;
};

// A board: its id (the PlatformIO board, as announced in hw) and its usable pins.
struct Board {
  const char* id;
  const BoardPin* pins;
  uint8_t count;
};

// One pin a component needs.
struct ComponentPin {
  const char* name;  // e.g. "in"
  uint8_t kind;      // one PinKind
};

// A component type the generic firmware can be wired with: what it announces and which pins it
// needs. What it does (checking its options, making its capability) is a ComponentImpl.
struct ComponentSpec {
  const char* type;        // e.g. "goal_gate"
  const char* capability;  // e.g. "goal_sensor"
  uint8_t version;         // e.g. 1
  const ComponentPin* pins;
  uint8_t pinCount;
};

}  // namespace kicker

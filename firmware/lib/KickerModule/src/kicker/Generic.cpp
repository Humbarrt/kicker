// The generic firmware's Arduino side: the wiring in flash, the components, the board's pins.
#ifdef ARDUINO

#include "Generic.h"

#include <EEPROM.h>
#include <string.h>

#include "../KickerModule.h"
#include "GoalGate.h"
#include "Generated.h"

namespace kicker {

// --- the wiring in flash ------------------------------------------------------------
// Layout: 'K' 'W' <format 1> <length lo> <length hi> <JSON …>

static const size_t kEepromSize = 4 + 1 + KM_MAX_WIRING_JSON;
static bool eepromStarted = false;

static void startEeprom() {
  if (!eepromStarted) {
    EEPROM.begin(kEepromSize);
    eepromStarted = true;
  }
}

size_t EepromWiringStore::load(char* buf, size_t cap) {
  startEeprom();
  if (EEPROM.read(0) != 'K' || EEPROM.read(1) != 'W' || EEPROM.read(2) != 1) return 0;
  size_t len = size_t(EEPROM.read(3)) | (size_t(EEPROM.read(4)) << 8);
  if (len == 0 || len > cap || len > KM_MAX_WIRING_JSON) return 0;
  for (size_t i = 0; i < len; i++) buf[i] = char(EEPROM.read(5 + i));
  return len;
}

bool EepromWiringStore::save(const char* data, size_t len) {
  if (len > KM_MAX_WIRING_JSON) return false;
  startEeprom();
  EEPROM.write(0, 'K');
  EEPROM.write(1, 'W');
  EEPROM.write(2, 1);
  EEPROM.write(3, uint8_t(len & 0xff));
  EEPROM.write(4, uint8_t(len >> 8));
  for (size_t i = 0; i < len; i++) EEPROM.write(5 + i, uint8_t(data[i]));
  return EEPROM.commit();
}

// --- components -------------------------------------------------------------------------

static const ComponentSpec* spec(const char* type) {
  for (uint8_t i = 0; i < generated::kComponentCount; i++) {
    if (strcmp(generated::kComponents[i].type, type) == 0) return &generated::kComponents[i];
  }
  return nullptr;
}

// goal_gate: GoalGate on one input; option level = the pin level while the beam is broken.
static const char* checkGoalGate(JsonObjectConst o) {
  for (JsonPairConst kv : o) {
    if (strcmp(kv.key().c_str(), "level") != 0) return "unknown option (goal_gate has: level)";
  }
  if (o["level"].isNull()) return nullptr;
  const char* l = o["level"].as<const char*>();
  return l && (strcmp(l, "low") == 0 || strcmp(l, "high") == 0) ? nullptr : "level is low or high";
}

static Capability* makeGoalGate(const char* instance, const uint8_t* gpios, JsonObjectConst o) {
  const char* l = o["level"] | "low";
  return new GoalGate(instance, gpios[0], strcmp(l, "high") == 0 ? HIGH : LOW);
}

const ComponentImpl kGenericComponents[] = {
    {spec("goal_gate"), checkGoalGate, makeGoalGate},
};
const uint8_t kGenericComponentCount = sizeof(kGenericComponents) / sizeof(kGenericComponents[0]);

// --- the module ---------------------------------------------------------------------------

static const Board* findBoard(const char* id) {
  for (uint8_t i = 0; i < generated::kBoardCount; i++) {
    if (strcmp(generated::kBoards[i].id, id) == 0) return &generated::kBoards[i];
  }
  return nullptr;
}

GenericModule* GenericModule::instance_ = nullptr;

GenericModule::GenericModule(KickerModule& km, const char* board)
    : km_(km), boardName_(board), board_(findBoard(board)), wiring_(kGenericComponents, kGenericComponentCount, board_, store_) {
  instance_ = this;
}

void GenericModule::begin() {
  km_.core().setWiring(&wiring_);
  wiring_.begin(km_.core());
  km_.onReady(onReady);
}

// Problems are logged once the server listens: an unknown board, a stored wiring not used.
void GenericModule::onReady(bool) {
  static bool told = false;
  if (!instance_ || told) return;
  told = true;
  if (!instance_->board_) {
    instance_->km_.log(KM_ERROR, "generic firmware: board %s unknown – nothing can be wired", instance_->boardName_);
  }
  if (instance_->wiring_.loadError()[0]) instance_->km_.log(KM_ERROR, "%s", instance_->wiring_.loadError());
}

}  // namespace kicker

#endif  // ARDUINO

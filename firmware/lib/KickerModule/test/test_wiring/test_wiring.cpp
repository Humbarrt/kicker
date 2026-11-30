// Native tests for the generic firmware's wiring (spec 11 §6). Run: pio test -e native
#include <ArduinoJson.h>
#include <unity.h>

#include <deque>
#include <memory>
#include <string>
#include <vector>

#include "kicker/Core.h"
#include "kicker/Wiring.h"

using namespace kicker;

// --- fakes ------------------------------------------------------------------------

class FakeIo : public Io {
 public:
  std::deque<char> input;
  std::string output;
  uint32_t now = 1000;
  int read() override {
    if (input.empty()) return -1;
    char c = input.front();
    input.pop_front();
    return static_cast<unsigned char>(c);
  }
  void write(const char* data, size_t len) override { output.append(data, len); }
  uint32_t micros() override { return now; }
  void send(const std::string& line) {
    for (char c : line + "\n") input.push_back(c);
  }
  std::vector<std::string> lines() {
    std::vector<std::string> out;
    size_t start = 0, nl;
    while ((nl = output.find('\n', start)) != std::string::npos) {
      out.push_back(output.substr(start, nl - start));
      start = nl + 1;
    }
    output.clear();
    return out;
  }
};

class MemStore : public WiringStore {
 public:
  std::string data;
  int saves = 0;
  bool broken = false;
  size_t load(char* buf, size_t cap) override {
    size_t n = data.size() < cap ? data.size() : cap;
    memcpy(buf, data.data(), n);
    return n;
  }
  bool save(const char* d, size_t len) override {
    if (broken) return false;
    data.assign(d, len);
    saves++;
    return true;
  }
};

// A light gate and an LED, like the real components but without hardware.
class FakeCap : public Capability {
 public:
  FakeCap(const char* instance, const char* id, uint8_t gpio, bool high) : Capability(instance, id, 1), gpio(gpio), high(high) {}
  uint8_t gpio;
  bool high;
};
static std::vector<std::unique_ptr<FakeCap>> made;

static const ComponentPin gatePins[] = {{"in", PinInput}};
static const ComponentPin ledPins[] = {{"data", PinOutput}, {"clock", PinOutput}};
static const ComponentSpec gateSpec = {"goal_gate", "goal_sensor", 1, gatePins, 1};
static const ComponentSpec ledSpec = {"led", "vendor.test/led", 1, ledPins, 2};

static const char* checkGate(JsonObjectConst o) {
  for (JsonPairConst kv : o) {
    if (strcmp(kv.key().c_str(), "level") != 0) return "unknown option";
  }
  if (o["level"].isNull()) return nullptr;
  const char* l = o["level"].as<const char*>();
  return l && (strcmp(l, "low") == 0 || strcmp(l, "high") == 0) ? nullptr : "level is low or high";
}
static Capability* makeGate(const char* instance, const uint8_t* gpios, JsonObjectConst o) {
  made.emplace_back(new FakeCap(instance, "goal_sensor", gpios[0], strcmp(o["level"] | "low", "high") == 0));
  return made.back().get();
}
static Capability* makeLed(const char* instance, const uint8_t* gpios, JsonObjectConst) {
  made.emplace_back(new FakeCap(instance, "vendor.test/led", gpios[0], false));
  return made.back().get();
}
static const ComponentImpl impls[] = {{&gateSpec, checkGate, makeGate}, {&ledSpec, nullptr, makeLed}};

static const BoardPin pins[] = {
    {0, PinInput | PinOutput | PinPwm, "GP0"}, {1, PinInput | PinOutput | PinPwm, "GP1"},
    {2, PinInput | PinOutput | PinPwm, "GP2"}, {26, PinInput | PinOutput | PinPwm | PinAnalog, "GP26"},
    {30, PinInput, "GP30"},  // input only, for the kind check
};
static const Board board = {"test_board", pins, sizeof(pins) / sizeof(pins[0])};

static const ModuleInfo info = {"kicker/generic", "kicker-generic", "1.0.0", "test_board", "uf2"};

static JsonDocument parse(const std::string& s) {
  JsonDocument d;
  TEST_ASSERT_FALSE_MESSAGE(deserializeJson(d, s), s.c_str());
  return d;
}

static Result checkJson(Wiring& w, const std::string& json) {
  JsonDocument d = parse(json);
  return w.check(d.as<JsonObjectConst>());
}

void setUp() { made.clear(); }
void tearDown() {}

// --- checks ----------------------------------------------------------------------

void test_check_codes() {
  MemStore store;
  Wiring w(impls, 2, &board, store);
  struct Case {
    const char* json;
    const char* code;  // nullptr = ok
  } cases[] = {
      {R"({"c":[]})", nullptr},
      {R"({"c":[{"type":"goal_gate","i":"a","pins":{"in":2}},{"type":"goal_gate","i":"b","pins":{"in":1},"o":{"level":"high"}}]})", nullptr},
      {R"({"c":[{"type":"led","i":"strip","pins":{"data":0,"clock":26}}]})", nullptr},
      {R"({})", nack::BadArgs},
      {R"({"c":[{"type":"servo","i":"a","pins":{}}]})", nack::UnknownComponent},
      {R"({"c":[{"type":"goal_gate","i":"A","pins":{"in":2}}]})", nack::BadArgs},
      {R"({"c":[{"type":"goal_gate","i":"a","pins":{"in":2}},{"type":"goal_gate","i":"a","pins":{"in":1}}]})", nack::BadArgs},
      {R"({"c":[{"type":"goal_gate","i":"a","pins":{}}]})", nack::BadPin},
      {R"({"c":[{"type":"goal_gate","i":"a","pins":{"in":7}}]})", nack::BadPin},
      {R"({"c":[{"type":"goal_gate","i":"a","pins":{"in":2,"out":3}}]})", nack::BadPin},
      {R"({"c":[{"type":"led","i":"a","pins":{"data":30,"clock":1}}]})", nack::BadPin},
      {R"({"c":[{"type":"goal_gate","i":"a","pins":{"in":2}},{"type":"goal_gate","i":"b","pins":{"in":2}}]})", nack::PinInUse},
      {R"({"c":[{"type":"goal_gate","i":"a","pins":{"in":2},"o":{"level":"mid"}}]})", nack::BadOption},
      {R"({"c":[{"type":"goal_gate","i":"a","pins":{"in":2},"o":5}]})", nack::BadOption},
  };
  for (const auto& c : cases) {
    Result r = checkJson(w, c.json);
    if (c.code == nullptr) {
      TEST_ASSERT_TRUE_MESSAGE(r.isOk(), c.json);
    } else {
      TEST_ASSERT_FALSE_MESSAGE(r.isOk(), c.json);
      TEST_ASSERT_EQUAL_STRING_MESSAGE(c.code, r.nackCode, c.json);
    }
  }
  Result r = checkJson(w, R"({"c":[{"type":"led","i":"a","pins":{"data":30,"clock":1}}]})");
  TEST_ASSERT_EQUAL_STRING("a.data: GP30 can't be an output", r.message);
}

void test_too_many() {
  MemStore store;
  Wiring w(impls, 2, &board, store);
  std::string json = R"({"c":[)";
  for (int i = 0; i <= Wiring::kMaxEntries; i++) json += std::string(i ? "," : "") + R"({"type":"goal_gate","i":"g)" + std::to_string(i) + R"(","pins":{"in":0}})";
  json += "]}";
  Result r = checkJson(w, json);
  TEST_ASSERT_EQUAL_STRING(nack::TooMany, r.nackCode);
}

void test_unknown_board_wires_nothing() {
  MemStore store;
  Wiring w(impls, 2, nullptr, store);
  TEST_ASSERT_EQUAL_STRING(nack::BadPin, checkJson(w, R"({"c":[{"type":"goal_gate","i":"a","pins":{"in":2}}]})").nackCode);
  TEST_ASSERT_TRUE(checkJson(w, R"({"c":[]})").isOk());
}

// --- over the protocol --------------------------------------------------------------

static int reboots = 0;

void test_protocol_read_set_reboot() {
  FakeIo io;
  MemStore store;
  Wiring w(impls, 2, &board, store);
  Core core(io, info);
  core.setUid("U1");
  core.setWiring(&w);
  reboots = 0;
  core.onReboot([] { reboots++; });
  TEST_ASSERT_EQUAL(0, w.begin(core));
  core.begin();
  JsonDocument ann = parse(io.lines()[0]);
  TEST_ASSERT_EQUAL(1, ann["wr"].as<int>());
  TEST_ASSERT_EQUAL(0, ann["caps"].as<JsonArray>().size());

  // read: nothing wired yet
  io.send(R"({"t":"wiring","id":1})");
  core.loop();
  auto out = io.lines();
  TEST_ASSERT_EQUAL(1, out.size());
  TEST_ASSERT_EQUAL_STRING(R"({"t":"wiring","id":1,"d":{"c":[]}})", out[0].c_str());

  // a bad one: nack, nothing stored, no reboot
  io.send(R"({"t":"wiring","id":2,"d":{"c":[{"type":"goal_gate","i":"a","pins":{"in":9}}]}})");
  core.loop();
  JsonDocument nack = parse(io.lines()[0]);
  TEST_ASSERT_EQUAL_STRING("nack", nack["t"]);
  TEST_ASSERT_EQUAL_STRING("bad_pin", nack["code"]);
  TEST_ASSERT_EQUAL(0, store.saves);
  TEST_ASSERT_EQUAL(0, reboots);

  // a good one: stored, ack, reboot
  const char* good = R"({"c":[{"type":"goal_gate","i":"a","pins":{"in":2},"o":{"level":"high"}},{"type":"goal_gate","i":"b","pins":{"in":1}}]})";
  io.send(std::string(R"({"t":"wiring","id":3,"d":)") + good + "}");
  core.loop();
  TEST_ASSERT_EQUAL_STRING(R"({"t":"ack","id":3})", io.lines()[0].c_str());
  TEST_ASSERT_EQUAL(1, reboots);
  TEST_ASSERT_EQUAL(1, store.saves);
  TEST_ASSERT_EQUAL_STRING(good, store.data.c_str());

  // the same id again: the same answer, not stored again
  io.send(std::string(R"({"t":"wiring","id":3,"d":)") + good + "}");
  core.loop();
  TEST_ASSERT_EQUAL_STRING(R"({"t":"ack","id":3})", io.lines()[0].c_str());
  TEST_ASSERT_EQUAL(1, store.saves);

  // read it back
  io.send(R"({"t":"wiring","id":4})");
  core.loop();
  TEST_ASSERT_EQUAL_STRING((std::string(R"({"t":"wiring","id":4,"d":)") + good + "}").c_str(), io.lines()[0].c_str());

  // the store fails: hw_fault
  store.broken = true;
  io.send(R"({"t":"wiring","id":5,"d":{"c":[]}})");
  core.loop();
  TEST_ASSERT_EQUAL_STRING("hw_fault", parse(io.lines()[0])["code"]);
}

void test_boot_makes_capabilities() {
  FakeIo io;
  MemStore store;
  store.data = R"({"c":[{"type":"goal_gate","i":"home","pins":{"in":2},"o":{"level":"high"}},{"type":"led","i":"strip","pins":{"data":0,"clock":1}}]})";
  Wiring w(impls, 2, &board, store);
  Core core(io, info);
  core.setUid("U1");
  core.setWiring(&w);
  TEST_ASSERT_EQUAL(2, w.begin(core));
  TEST_ASSERT_EQUAL_STRING("", w.loadError());
  TEST_ASSERT_EQUAL(2, made.size());
  TEST_ASSERT_EQUAL(2, made[0]->gpio);
  TEST_ASSERT_TRUE(made[0]->high);
  core.begin();
  JsonDocument ann = parse(io.lines()[0]);
  JsonArray caps = ann["caps"];
  TEST_ASSERT_EQUAL(2, caps.size());
  TEST_ASSERT_EQUAL_STRING("home", caps[0]["i"]);
  TEST_ASSERT_EQUAL_STRING("goal_sensor", caps[0]["c"]);
  TEST_ASSERT_EQUAL_STRING("strip", caps[1]["i"]);
}

void test_stored_wiring_that_no_longer_fits() {
  FakeIo io;
  MemStore store;
  store.data = R"({"c":[{"type":"servo","i":"arm","pins":{"pwm":0}}]})";  // an older firmware's component
  Wiring w(impls, 2, &board, store);
  Core core(io, info);
  core.setWiring(&w);
  TEST_ASSERT_EQUAL(0, w.begin(core));
  TEST_ASSERT_EQUAL_STRING("the stored wiring wasn't used: unknown_component servo", w.loadError());
  // the server still sees what is stored, so it can be fixed
  core.setUid("U1");
  core.begin();
  io.lines();
  io.send(R"({"t":"wiring","id":1})");
  core.loop();
  TEST_ASSERT_TRUE(io.lines()[0].find("servo") != std::string::npos);

  MemStore junk;
  junk.data = "{nope";
  Wiring w2(impls, 2, &board, junk);
  TEST_ASSERT_EQUAL(0, w2.begin(core));
  TEST_ASSERT_EQUAL_STRING("the stored wiring isn't valid JSON", w2.loadError());
}

void test_module_without_wiring() {
  FakeIo io;
  Core core(io, info);
  core.setUid("U1");
  core.begin();
  JsonDocument ann = parse(io.lines()[0]);
  TEST_ASSERT_TRUE(ann["wr"].isNull());
  io.send(R"({"t":"wiring","id":1})");
  core.loop();
  JsonDocument err = parse(io.lines()[0]);
  TEST_ASSERT_EQUAL_STRING("err", err["t"]);
  TEST_ASSERT_EQUAL_STRING("unknown_type", err["code"]);
  TEST_ASSERT_EQUAL(1, err["ref"].as<int>());
}

int main() {
  UNITY_BEGIN();
  RUN_TEST(test_check_codes);
  RUN_TEST(test_too_many);
  RUN_TEST(test_unknown_board_wires_nothing);
  RUN_TEST(test_protocol_read_set_reboot);
  RUN_TEST(test_boot_makes_capabilities);
  RUN_TEST(test_stored_wiring_that_no_longer_fits);
  RUN_TEST(test_module_without_wiring);
  return UNITY_END();
}

#include "Wiring.h"

#include <stdarg.h>
#include <stdio.h>
#include <string.h>

namespace kicker {

static bool validName(const char* s) {
  if (!s || !*s || strlen(s) > Wiring::kMaxName) return false;
  if (*s < 'a' || *s > 'z') return false;
  for (const char* p = s; *p; p++) {
    bool ok = (*p >= 'a' && *p <= 'z') || (*p >= '0' && *p <= '9') || *p == '_';
    if (!ok) return false;
  }
  return true;
}

static const char* kindName(uint8_t kind) {
  switch (kind) {
    case PinInput: return "an input";
    case PinOutput: return "an output";
    case PinPwm: return "a PWM output";
    case PinAnalog: return "an analog input";
  }
  return "that";
}

Result Wiring::fail(const char* code, const char* fmt, ...) {
  va_list args;
  va_start(args, fmt);
  vsnprintf(why_, sizeof(why_), fmt, args);
  va_end(args);
  return Result::fail(code, why_);
}

const ComponentImpl* Wiring::impl(const char* type) const {
  if (!type) return nullptr;
  for (uint8_t i = 0; i < implCount_; i++) {
    if (strcmp(impls_[i].spec->type, type) == 0) return &impls_[i];
  }
  return nullptr;
}

const BoardPin* Wiring::boardPin(uint8_t gpio) const {
  if (!board_) return nullptr;
  for (uint8_t i = 0; i < board_->count; i++) {
    if (board_->pins[i].gpio == gpio) return &board_->pins[i];
  }
  return nullptr;
}

Result Wiring::check(JsonObjectConst d) {
  JsonArrayConst c = d["c"].as<JsonArrayConst>();
  if (c.isNull()) return fail(nack::BadArgs, "c must be a list");
  if (c.size() > kMaxEntries) return fail(nack::TooMany, "%u components, at most %u", unsigned(c.size()), unsigned(kMaxEntries));

  bool used[256] = {false};  // gpio → taken
  const char* names[kMaxEntries] = {};
  uint8_t n = 0;
  for (JsonObjectConst e : c) {
    if (e.isNull()) return fail(nack::BadArgs, "every entry must be an object");
    const char* type = e["type"].as<const char*>();
    const char* name = e["i"].as<const char*>();
    const ComponentImpl* im = impl(type);
    if (!im) return fail(nack::UnknownComponent, "%s", type ? type : "(no type)");
    if (!validName(name)) {
      return fail(nack::BadArgs, "%s: instance names are a-z, 0-9 and _, start with a letter, at most %u long",
                  name ? name : "(no name)", unsigned(kMaxName));
    }
    for (uint8_t i = 0; i < n; i++) {
      if (strcmp(names[i], name) == 0) return fail(nack::BadArgs, "%s is used twice", name);
    }
    names[n++] = name;

    JsonObjectConst pins = e["pins"].as<JsonObjectConst>();
    if (pins.isNull()) return fail(nack::BadPin, "%s: pins must be an object", name);
    for (JsonPairConst kv : pins) {  // no pins the component doesn't have
      bool known = false;
      for (uint8_t p = 0; p < im->spec->pinCount; p++) known |= strcmp(im->spec->pins[p].name, kv.key().c_str()) == 0;
      if (!known) return fail(nack::BadPin, "%s: %s has no pin %s", name, im->spec->type, kv.key().c_str());
    }
    for (uint8_t p = 0; p < im->spec->pinCount; p++) {
      const ComponentPin& want = im->spec->pins[p];
      JsonVariantConst v = pins[want.name];
      if (!v.is<int>() || v.as<int>() < 0 || v.as<int>() > 255) return fail(nack::BadPin, "%s: pin %s is missing", name, want.name);
      uint8_t gpio = uint8_t(v.as<int>());
      const BoardPin* bp = boardPin(gpio);
      if (!bp) return fail(nack::BadPin, "%s.%s: GPIO %u isn't usable on this board", name, want.name, unsigned(gpio));
      if (!(bp->kinds & want.kind)) return fail(nack::BadPin, "%s.%s: %s can't be %s", name, want.name, bp->label, kindName(want.kind));
      if (used[gpio]) return fail(nack::PinInUse, "%s.%s: %s is already used", name, want.name, bp->label);
      used[gpio] = true;
    }

    JsonVariantConst o = e["o"];
    if (!o.isNull() && !o.is<JsonObjectConst>()) return fail(nack::BadOption, "%s: o must be an object", name);
    JsonDocument empty;
    JsonObjectConst opts = o.isNull() ? empty.to<JsonObject>() : o.as<JsonObjectConst>();
    if (im->check) {
      if (const char* why = im->check(opts)) return fail(nack::BadOption, "%s: %s", name, why);
    }
  }
  return Result::ok();
}

Result Wiring::apply(JsonObjectConst d) {
  Result r = check(d);
  if (!r.isOk()) return r;
  JsonDocument doc;
  doc["c"] = d["c"];
  char buf[KM_MAX_WIRING_JSON];
  size_t need = measureJson(doc);
  if (need >= sizeof(buf)) return fail(nack::TooMany, "the wiring takes %u bytes, at most %u", unsigned(need), unsigned(sizeof(buf) - 1));
  size_t len = serializeJson(doc, buf, sizeof(buf));
  if (!store_.save(buf, len)) return fail(nack::HwFault, "couldn't store the wiring");
  memcpy(json_, buf, len);
  json_[len] = '\0';
  len_ = len;
  return Result::ok();
}

void Wiring::report(JsonObject d) {
  JsonDocument doc;
  if (len_ > 0 && !deserializeJson(doc, json_, len_) && doc["c"].is<JsonArray>()) {
    d["c"] = doc["c"];
  } else {
    d["c"].to<JsonArray>();
  }
}

uint8_t Wiring::begin(Core& core) {
  loadError_[0] = '\0';
  len_ = store_.load(json_, sizeof(json_) - 1);
  if (len_ >= sizeof(json_)) len_ = 0;
  json_[len_] = '\0';
  if (len_ == 0) return 0;

  JsonDocument doc;
  if (deserializeJson(doc, json_, len_)) {
    snprintf(loadError_, sizeof(loadError_), "the stored wiring isn't valid JSON");
    return 0;
  }
  Result r = check(doc.as<JsonObjectConst>());
  if (!r.isOk()) {
    snprintf(loadError_, sizeof(loadError_), "the stored wiring wasn't used: %s %s", r.nackCode, r.message ? r.message : "");
    return 0;
  }
  uint8_t made = 0;
  for (JsonObjectConst e : doc["c"].as<JsonArrayConst>()) {
    const ComponentImpl* im = impl(e["type"].as<const char*>());
    strncpy(names_[made], e["i"].as<const char*>(), kMaxName);
    names_[made][kMaxName] = '\0';
    uint8_t gpios[8] = {0};
    for (uint8_t p = 0; p < im->spec->pinCount && p < 8; p++) gpios[p] = uint8_t(e["pins"][im->spec->pins[p].name].as<int>());
    JsonDocument empty;
    JsonObjectConst opts = e["o"].is<JsonObjectConst>() ? e["o"].as<JsonObjectConst>() : empty.to<JsonObject>();
    Capability* cap = im->make(names_[made], gpios, opts);
    if (cap && core.add(*cap)) made++;
  }
  return made;
}

}  // namespace kicker

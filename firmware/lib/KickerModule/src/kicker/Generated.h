#pragma once
// Generated from firmware/boards.json and firmware/components.json by `go generate ./...` in server/ – don't edit.
#include "WiringTypes.h"

namespace kicker {
namespace generated {

// Raspberry Pi Pico W
static const BoardPin kPins_rpipicow[] = {
    {0, PinInput | PinOutput | PinPwm, "GP0"},
    {1, PinInput | PinOutput | PinPwm, "GP1"},
    {2, PinInput | PinOutput | PinPwm, "GP2"},
    {3, PinInput | PinOutput | PinPwm, "GP3"},
    {4, PinInput | PinOutput | PinPwm, "GP4"},
    {5, PinInput | PinOutput | PinPwm, "GP5"},
    {6, PinInput | PinOutput | PinPwm, "GP6"},
    {7, PinInput | PinOutput | PinPwm, "GP7"},
    {8, PinInput | PinOutput | PinPwm, "GP8"},
    {9, PinInput | PinOutput | PinPwm, "GP9"},
    {10, PinInput | PinOutput | PinPwm, "GP10"},
    {11, PinInput | PinOutput | PinPwm, "GP11"},
    {12, PinInput | PinOutput | PinPwm, "GP12"},
    {13, PinInput | PinOutput | PinPwm, "GP13"},
    {14, PinInput | PinOutput | PinPwm, "GP14"},
    {15, PinInput | PinOutput | PinPwm, "GP15"},
    {16, PinInput | PinOutput | PinPwm, "GP16"},
    {17, PinInput | PinOutput | PinPwm, "GP17"},
    {18, PinInput | PinOutput | PinPwm, "GP18"},
    {19, PinInput | PinOutput | PinPwm, "GP19"},
    {20, PinInput | PinOutput | PinPwm, "GP20"},
    {21, PinInput | PinOutput | PinPwm, "GP21"},
    {22, PinInput | PinOutput | PinPwm, "GP22"},
    {26, PinInput | PinOutput | PinPwm | PinAnalog, "GP26"},
    {27, PinInput | PinOutput | PinPwm | PinAnalog, "GP27"},
    {28, PinInput | PinOutput | PinPwm | PinAnalog, "GP28"},
};

// Waveshare RP2040-Zero
static const BoardPin kPins_waveshare_rp2040_zero[] = {
    {0, PinInput | PinOutput | PinPwm, "GP0"},
    {1, PinInput | PinOutput | PinPwm, "GP1"},
    {2, PinInput | PinOutput | PinPwm, "GP2"},
    {3, PinInput | PinOutput | PinPwm, "GP3"},
    {4, PinInput | PinOutput | PinPwm, "GP4"},
    {5, PinInput | PinOutput | PinPwm, "GP5"},
    {6, PinInput | PinOutput | PinPwm, "GP6"},
    {7, PinInput | PinOutput | PinPwm, "GP7"},
    {8, PinInput | PinOutput | PinPwm, "GP8"},
    {9, PinInput | PinOutput | PinPwm, "GP9"},
    {10, PinInput | PinOutput | PinPwm, "GP10"},
    {11, PinInput | PinOutput | PinPwm, "GP11"},
    {12, PinInput | PinOutput | PinPwm, "GP12"},
    {13, PinInput | PinOutput | PinPwm, "GP13"},
    {14, PinInput | PinOutput | PinPwm, "GP14"},
    {15, PinInput | PinOutput | PinPwm, "GP15"},
    {26, PinInput | PinOutput | PinPwm | PinAnalog, "GP26"},
    {27, PinInput | PinOutput | PinPwm | PinAnalog, "GP27"},
    {28, PinInput | PinOutput | PinPwm | PinAnalog, "GP28"},
    {29, PinInput | PinOutput | PinPwm | PinAnalog, "GP29"},
};

static const Board kBoards[] = {
    {"rpipicow", kPins_rpipicow, 26},
    {"waveshare_rp2040_zero", kPins_waveshare_rp2040_zero, 20},
};
static const uint8_t kBoardCount = 2;

// Light gate
static const ComponentPin kPins_goal_gate[] = {{"in", PinInput}};

static const ComponentSpec kComponents[] = {
    {"goal_gate", "goal_sensor", 1, kPins_goal_gate, 1},
};
static const uint8_t kComponentCount = 1;

}  // namespace generated
}  // namespace kicker

// A screen driver: pushes the core's framebuffer to the panel – only the parts that changed.
#pragma once
#include <stdint.h>

#include "Canvas.h"

class Screen {
public:
	virtual ~Screen() {}
	virtual bool begin() = 0;                       // false: the panel doesn't answer
	virtual void push(const kd::Canvas& c) = 0;     // the changed parts of the frame
	virtual void power(bool on) = 0;                // panel (and backlight) on / off
	virtual void brightness(uint8_t percent) = 0;   // 0–100
};

Screen* makeScreen(); // the one of the build settings (Config.h)

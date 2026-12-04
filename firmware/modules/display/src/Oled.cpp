// SSD1306 and SH1106 OLEDs over I²C. The mono canvas already is in their page format (a byte is 8
// pixels down, bit 0 on top), so a page goes out as it is; pages that didn't change are skipped.
#include "Config.h"
#if KD_MONO
#include <Arduino.h>
#include <Wire.h>
#include <string.h>

#include "Screen.h"

namespace {

class Oled : public Screen {
public:
	bool begin() override {
		Wire.setSDA(KD_SDA);
		Wire.setSCL(KD_SCL);
		Wire.begin();
		Wire.setClock(KD_I2C_HZ);
		Wire.beginTransmission(KD_I2C_ADDR);
		if (Wire.endTransmission() != 0) return false;
		const uint8_t init[] = {
		    0xAE,                         // display off
		    0xD5, 0x80,                   // clock
		    0xA8, KD_H - 1,               // multiplex
		    0xD3, 0x00,                   // display offset
		    0x40,                         // start line 0
#if KD_SCREEN == KD_SH1106
		    0xAD, 0x8B,                   // DC-DC on
#else
		    0x8D, 0x14,                   // charge pump on
		    0x20, 0x02,                   // page addressing (the SH1106 has only that)
#endif
		    0xA1, 0xC8,                   // flipped so that the pins are at the top
		    0xDA, KD_H == 32 ? 0x02 : 0x12, // COM pins
		    0x81, 0xCF,                   // contrast
		    0xD9, 0xF1,                   // pre-charge
		    0xDB, 0x40,                   // VCOM detect
		    0xA4,                         // show the RAM
		    0xA6,                         // not inverted
		};
		command(init, sizeof init);
		memset(sent_, 0xA5, sizeof sent_); // nothing sent yet: every page differs
		power(true);
		return true;
	}

	void push(const kd::Canvas& c) override {
		const uint8_t* buf = static_cast<const kd::MonoCanvas&>(c).buffer();
		for (int page = 0; page < KD_H / 8; page++) {
			const uint8_t* row = buf + page * KD_W;
			if (memcmp(row, sent_ + page * KD_W, KD_W) == 0) continue;
			const int col = KD_SCREEN == KD_SH1106 ? 2 : 0; // the SH1106 has 132 columns
			const uint8_t at[] = {uint8_t(0xB0 | page), uint8_t(col & 0x0F), uint8_t(0x10 | (col >> 4))};
			command(at, sizeof at);
			for (int x = 0; x < KD_W; x += 32) { // the Wire buffer is small: 32 bytes at a time
				Wire.beginTransmission(KD_I2C_ADDR);
				Wire.write(0x40);
				Wire.write(row + x, KD_W - x < 32 ? KD_W - x : 32);
				Wire.endTransmission();
			}
			memcpy(sent_ + page * KD_W, row, KD_W);
		}
	}

	void power(bool on) override {
		uint8_t c = on ? 0xAF : 0xAE;
		command(&c, 1);
	}

	void brightness(uint8_t percent) override {
		const uint8_t c[] = {0x81, uint8_t(percent * 255 / 100)};
		command(c, sizeof c);
	}

private:
	uint8_t sent_[KD_W * KD_H / 8];

	void command(const uint8_t* c, size_t n) {
		Wire.beginTransmission(KD_I2C_ADDR);
		Wire.write(0x00);
		Wire.write(c, n);
		Wire.endTransmission();
	}
};

} // namespace

Screen* makeScreen() { return new Oled(); }
#endif

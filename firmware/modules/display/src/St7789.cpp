// ST7789 color TFTs over SPI. Rows that changed since the last frame (by a checksum per row) go
// out; the panel takes RGB565 high byte first.
#include "Config.h"
#if KD_SCREEN == KD_ST7789
#include <Arduino.h>
#include <SPI.h>

#include "Screen.h"

namespace {

class St7789 : public Screen {
public:
	bool begin() override {
		pinMode(KD_DC, OUTPUT);
		pinMode(KD_CS, OUTPUT);
		digitalWrite(KD_CS, HIGH);
		SPI.setSCK(KD_SCK);
		SPI.setTX(KD_MOSI);
		SPI.begin();
		if (KD_RST >= 0) {
			pinMode(KD_RST, OUTPUT);
			digitalWrite(KD_RST, LOW);
			delay(10);
			digitalWrite(KD_RST, HIGH);
			delay(120);
		}
		command(0x01); // software reset
		delay(150);
		command(0x11); // out of sleep
		delay(120);
		command(0x3A, 0x55); // 16 bits per pixel
		command(0x36, KD_MADCTL);
		command(KD_INVERT ? 0x21 : 0x20);
		command(0x13); // normal mode
		for (auto& h : sums_) h = 0xFFFFFFFF; // nothing sent yet
		if (KD_BL >= 0) {
			pinMode(KD_BL, OUTPUT);
			analogWriteRange(255);
		}
		power(true);
		return true; // the bus is write-only: no way to ask the panel
	}

	void push(const kd::Canvas& c) override {
		const uint16_t* buf = static_cast<const kd::Rgb565Canvas&>(c).buffer();
		int y = 0;
		while (y < KD_H) {
			// the next run of changed rows
			while (y < KD_H && sum(buf + y * KD_W) == sums_[y]) y++;
			if (y >= KD_H) break;
			int y0 = y;
			while (y < KD_H && sum(buf + y * KD_W) != sums_[y]) {
				sums_[y] = sum(buf + y * KD_W);
				y++;
			}
			window(0, y0, KD_W - 1, y - 1);
			SPI.beginTransaction(SPISettings(KD_SPI_HZ, MSBFIRST, SPI_MODE0));
			digitalWrite(KD_DC, HIGH);
			digitalWrite(KD_CS, LOW);
			for (int r = y0; r < y; r++) {
				const uint16_t* p = buf + r * KD_W;
				for (int x = 0; x < KD_W; x++) line_[x] = uint16_t((p[x] >> 8) | (p[x] << 8));
				SPI.transfer(line_, nullptr, KD_W * 2);
			}
			digitalWrite(KD_CS, HIGH);
			SPI.endTransaction();
		}
	}

	void power(bool on) override {
		command(on ? 0x29 : 0x28); // display on / off
		if (KD_BL >= 0) analogWrite(KD_BL, on ? level_ : 0);
	}

	void brightness(uint8_t percent) override {
		level_ = uint8_t(percent * 255 / 100);
		if (KD_BL >= 0) analogWrite(KD_BL, level_);
	}

private:
	uint32_t sums_[KD_H];
	uint16_t line_[KD_W];
	uint8_t level_ = 255;

	static uint32_t sum(const uint16_t* row) { // FNV-1a over a row
		uint32_t h = 2166136261u;
		for (int x = 0; x < KD_W; x++) h = (h ^ row[x]) * 16777619u;
		return h;
	}

	void command(uint8_t c, int arg = -1) {
		SPI.beginTransaction(SPISettings(KD_SPI_HZ, MSBFIRST, SPI_MODE0));
		digitalWrite(KD_CS, LOW);
		digitalWrite(KD_DC, LOW);
		SPI.transfer(c);
		if (arg >= 0) {
			digitalWrite(KD_DC, HIGH);
			SPI.transfer(uint8_t(arg));
		}
		digitalWrite(KD_CS, HIGH);
		SPI.endTransaction();
	}

	void window(int x0, int y0, int x1, int y1) {
		x0 += KD_XOFF, x1 += KD_XOFF, y0 += KD_YOFF, y1 += KD_YOFF;
		const uint8_t cols[] = {uint8_t(x0 >> 8), uint8_t(x0), uint8_t(x1 >> 8), uint8_t(x1)};
		const uint8_t rows[] = {uint8_t(y0 >> 8), uint8_t(y0), uint8_t(y1 >> 8), uint8_t(y1)};
		data(0x2A, cols);
		data(0x2B, rows);
		command(0x2C); // memory write follows
	}

	void data(uint8_t c, const uint8_t (&d)[4]) {
		SPI.beginTransaction(SPISettings(KD_SPI_HZ, MSBFIRST, SPI_MODE0));
		digitalWrite(KD_CS, LOW);
		digitalWrite(KD_DC, LOW);
		SPI.transfer(c);
		digitalWrite(KD_DC, HIGH);
		for (uint8_t b : d) SPI.transfer(b);
		digitalWrite(KD_CS, HIGH);
		SPI.endTransaction();
	}
};

} // namespace

Screen* makeScreen() { return new St7789(); }
#endif

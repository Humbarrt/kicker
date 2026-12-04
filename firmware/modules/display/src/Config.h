// Build settings of the display module: the screen and its pins (platformio.ini build_flags).
#pragma once

#define KD_SSD1306 1 // 0.96" / 0.91" OLEDs, I²C
#define KD_SH1106 2  // 1.3" OLEDs, I²C (132 columns, 2 hidden)
#define KD_ST7789 3  // color TFTs, SPI

#ifndef KD_SCREEN
#define KD_SCREEN KD_SSD1306
#endif
#ifndef KD_W
#define KD_W 128
#endif
#ifndef KD_H
#define KD_H 64
#endif

// I²C (OLEDs): pins, address, clock
#ifndef KD_SDA
#define KD_SDA 4
#endif
#ifndef KD_SCL
#define KD_SCL 5
#endif
#ifndef KD_I2C_ADDR
#define KD_I2C_ADDR 0x3C
#endif
#ifndef KD_I2C_HZ
#define KD_I2C_HZ 1000000 // most OLED boards take 1 MHz; 400000 if the screen shows garbage
#endif

// SPI (TFTs): pins (-1 = not connected), clock, where the visible area starts in the controller's
// memory, rotation (MADCTL) and whether colors are inverted (most IPS panels need it)
#ifndef KD_SCK
#define KD_SCK 2
#endif
#ifndef KD_MOSI
#define KD_MOSI 3
#endif
#ifndef KD_CS
#define KD_CS 5
#endif
#ifndef KD_DC
#define KD_DC 6
#endif
#ifndef KD_RST
#define KD_RST 7
#endif
#ifndef KD_BL
#define KD_BL 8
#endif
#ifndef KD_SPI_HZ
#define KD_SPI_HZ 62500000
#endif
#ifndef KD_XOFF
#define KD_XOFF 0
#endif
#ifndef KD_YOFF
#define KD_YOFF 0
#endif
#ifndef KD_MADCTL
#define KD_MADCTL 0x60 // landscape (row/column exchange + mirror)
#endif
#ifndef KD_INVERT
#define KD_INVERT 1
#endif

#define KD_MONO (KD_SCREEN != KD_ST7789)

#!/usr/bin/env bash
# Builds the display core for the browser (spec 12 §2): web/static/display/kicker-display.wasm.
#
#   tools/build-wasm.sh            (from firmware/lib/KickerDisplay; make wasm from the top)
#
# Needs Zig as the compiler (it brings clang, libc++ and the WASI libc): pip install ziglang==0.17.1.
# The versions of Zig and ArduinoJson are pinned, so the file comes out byte for byte the same on
# every machine – CI rebuilds it and fails if the checked-in one differs.
set -euo pipefail
cd "$(dirname "$0")/.."
out=../../../web/static/display/kicker-display.wasm
json=${ARDUINOJSON:-.pio/libdeps/native/ArduinoJson/src}
if [ ! -f "$json/ArduinoJson.h" ]; then
	pio pkg install -e native >/dev/null
fi
want=0.17.1
have=$(python3 -m ziglang version)
if [ "$have" != "$want" ]; then
	echo "zig $have, want $want: pip install ziglang==$want" >&2
	exit 1
fi
mkdir -p "$(dirname "$out")"
python3 -m ziglang c++ -target wasm32-wasi -mexec-model=reactor -Os -s -fno-exceptions -fno-rtti -std=c++17 \
	-Isrc/kicker_display -I"$json" wasm/kd_wasm.cpp src/kicker_display/*.cpp -Wl,--export-dynamic -o "$out"
echo "$out: $(wc -c <"$out") bytes"

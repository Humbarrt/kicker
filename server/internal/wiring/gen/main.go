// Command gen writes the generic firmware's board and component tables (spec 11 §6) from
// firmware/boards.json and firmware/components.json: wiring/spec_gen.go for the server and
// kicker/Generated.h for the firmware library. Run via `go generate ./...` in server/.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/Humbarrt/kicker/server/internal/wiring"
)

func main() {
	// go generate runs in server/internal/wiring
	firmware := filepath.Join("..", "..", "..", "firmware")
	src, err := wiring.ReadSources(firmware)
	if err != nil {
		fail(err)
	}
	goSrc, err := src.GoSource()
	if err != nil {
		fail(err)
	}
	h, err := src.Header()
	if err != nil {
		fail(err)
	}
	write("spec_gen.go", goSrc)
	write(filepath.Join(firmware, "lib", "KickerModule", "src", "kicker", "Generated.h"), h)
}

func write(path string, data []byte) {
	if err := os.WriteFile(path, data, 0o644); err != nil {
		fail(err)
	}
	fmt.Println("wrote", path)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "wiring gen:", err)
	os.Exit(1)
}

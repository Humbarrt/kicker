package virtual

import (
	"encoding/base64"
	"encoding/json"
	"hash/crc32"
	"testing"

	"github.com/Humbarrt/kicker/server/internal/protocol"
)

func cmd(t *testing.T, d *Display, name string, v any) *protocol.Nack {
	t.Helper()
	raw, _ := json.Marshal(v)
	return d.OnCommand(displayInstance, name, raw)
}

func TestSimulatedDisplay(t *testing.T) {
	p, err := ParseDisplay("160x128")
	if err != nil || p.Px != "rgb565" || p.Img != 64 {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := ParseDisplay("128x64:grey"); err == nil {
		t.Error("unknown format accepted")
	}
	d := NewDisplay("d", p)
	if n := cmd(t, d, "anim", protocol.DisplayAnim{Name: "goal_for"}); n != nil {
		t.Fatalf("anim: %+v", n)
	}
	if n := cmd(t, d, "anim", protocol.DisplayAnim{Name: "dance"}); n == nil || n.Code != protocol.NackUnknownCommand {
		t.Errorf("unknown animation: %+v", n)
	}
	if name, count := d.LastAnim(); name != "goal_for" || count != 1 {
		t.Errorf("last animation %s (%d)", name, count)
	}

	pic := make([]byte, 64*64*2)
	for i := range pic {
		pic[i] = byte(i)
	}
	for o := 0; o < len(pic); o += 600 {
		end := min(o+600, len(pic))
		if n := cmd(t, d, "img", protocol.DisplayImg{H: "abcd1234", O: o, Data: base64.StdEncoding.EncodeToString(pic[o:end])}); n != nil {
			t.Fatalf("piece at %d: %+v", o, n)
		}
	}
	if n := cmd(t, d, "img_end", protocol.DisplayImgEnd{H: "abcd1234", CRC32: crc32.ChecksumIEEE(pic) + 1}); n == nil {
		t.Error("a damaged picture was accepted")
	}
	cmd(t, d, "img", protocol.DisplayImg{H: "abcd1234", O: 0, Data: base64.StdEncoding.EncodeToString(pic[:600])})
	if n := cmd(t, d, "img_end", protocol.DisplayImgEnd{H: "abcd1234", CRC32: crc32.ChecksumIEEE(pic)}); n == nil {
		t.Error("an incomplete picture was accepted")
	}
	for o := 0; o < len(pic); o += 600 {
		cmd(t, d, "img", protocol.DisplayImg{H: "abcd1234", O: o, Data: base64.StdEncoding.EncodeToString(pic[o:min(o+600, len(pic))])})
	}
	if n := cmd(t, d, "img_end", protocol.DisplayImgEnd{H: "abcd1234", CRC32: crc32.ChecksumIEEE(pic)}); n != nil {
		t.Fatalf("img_end: %+v", n)
	}
	if got := d.Pictures(); len(got) != 1 || got[0] != "abcd1234" || len(d.Picture("abcd1234")) != len(pic) {
		t.Errorf("pictures: %v", got)
	}
	if _, count := d.LastAnim(); count != 1 {
		t.Error("a picture counted as an animation")
	}
}

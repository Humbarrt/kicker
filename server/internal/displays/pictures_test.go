package displays

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"

	"github.com/Humbarrt/kicker/server/internal/engine"
	"github.com/Humbarrt/kicker/server/internal/modules"
	"github.com/Humbarrt/kicker/server/internal/modules/session"
	"github.com/Humbarrt/kicker/server/internal/modules/virtual"
	"github.com/Humbarrt/kicker/server/internal/protocol"
)

// a 200×100 picture: the left half red, the right half blue, a green band in the middle.
func testPicture() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 200, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 200; x++ {
			c := color.RGBA{255, 0, 0, 255}
			if x >= 100 {
				c = color.RGBA{0, 0, 255, 255}
			}
			if x >= 95 && x < 105 {
				c = color.RGBA{0, 255, 0, 255}
			}
			img.Set(x, y, c)
		}
	}
	return img
}

func pixel(data []byte, size, x, y int) uint16 {
	i := (y*size + x) * 2
	return uint16(data[i])<<8 | uint16(data[i+1])
}

func TestRGB565(t *testing.T) {
	data := RGB565(testPicture(), 10) // the centred square: x 50…150
	if len(data) != 10*10*2 {
		t.Fatalf("%d bytes", len(data))
	}
	for _, c := range []struct {
		x    int
		want uint16
	}{{0, 0xF800}, {3, 0xF800}, {6, 0x001F}, {9, 0x001F}} {
		if got := pixel(data, 10, c.x, 5); got != c.want {
			t.Errorf("x %d: %04x, want %04x (big-endian RGB565)", c.x, got, c.want)
		}
	}
	// the green band (10 px of 100) is averaged into the two middle pixels
	if g := pixel(data, 10, 5, 0) >> 5 & 0x3F; g == 0 || g == 0x3F {
		t.Errorf("middle pixel green %d: not averaged", g)
	}
	if PictureHash(data) != PictureHash(RGB565(testPicture(), 10)) || len(PictureHash(data)) != 8 {
		t.Error("the hash is 8 hex digits and stable")
	}

	pieces, end := Pieces("abcd", bytes.Repeat([]byte{7}, 8192))
	if len(pieces) != 14 || pieces[13].O != 7800 || end.H != "abcd" {
		t.Fatalf("pieces: %d, last at %d", len(pieces), pieces[len(pieces)-1].O)
	}
	if raw, _ := base64.StdEncoding.DecodeString(pieces[0].Data); len(raw) != PieceSize {
		t.Errorf("a piece has %d bytes", len(raw))
	}
}

// The whole way with the real module host: a color display gets the player's picture in pieces
// after it asks for it, a monochrome one never gets pictures.
func TestPicturesToADisplay(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var pngData bytes.Buffer
	_ = png.Encode(&pngData, testPicture())

	colour := virtual.NewDisplay("disp-home", mustParse(t, "320x240"))
	mono := virtual.NewDisplay("disp-away", mustParse(t, "128x64:mono"))
	var svc *Service
	host, err := modules.New(modules.Options{
		Store: modules.NewMemoryStore(), Virtual: []*virtual.Module{colour.Module, mono.Module}, AutoAdoptVirtual: true,
		Session: session.Options{CommandWait: 200 * time.Millisecond},
		OnEvent: func(e modules.Event) {
			switch ev := e.(type) {
			case modules.ModulesChanged:
				svc.Kick()
			case modules.CapabilityEvent:
				if ev.Name == "img_missing" {
					svc.ImageMissing(ev.UID, ev.Instance, ev.Data.(*protocol.DisplayImgMissing).H)
				}
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	svc = New(Options{Host: host, Settings: memSettings{},
		Player: func(_ context.Context, id int64) (Player, bool) {
			return Player{Name: "Anna", Color: "#e4572e", Avatar: "a1"}, id == 7
		},
		Picture: func(avatar string) ([]byte, error) { return pngData.Bytes(), nil },
	})
	go func() { _ = host.Run(ctx) }()
	go svc.Run(ctx)

	v := engine.DisplayView{Phase: engine.DisplayIdle, Players: []engine.DisplayPlayer{{PlayerID: 7}}, Msg: engine.MsgWaiting}
	svc.SetViews(v, v, true)
	want := PictureHash(RGB565(testPicture(), 64))
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if p := colour.Picture(want); p != nil {
			if !bytes.Equal(p, RGB565(testPicture(), 64)) {
				t.Fatal("the picture arrived damaged")
			}
			st := colour.State()
			if st == nil || st.Pl[0].Img == nil || *st.Pl[0].Img != want {
				t.Fatalf("color state: %+v", st)
			}
			if st := mono.State(); st == nil || st.Pl[0].Img != nil || len(mono.Pictures()) != 0 {
				t.Fatalf("mono display: %+v", st)
			}
			return
		}
		svc.Kick()
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no picture; the display has %v, state %+v", colour.Pictures(), colour.State())
}

func mustParse(t *testing.T, s string) protocol.DisplayParams {
	t.Helper()
	p, err := virtual.ParseDisplay(s)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

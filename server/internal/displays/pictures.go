package displays

import (
	"bytes"
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"image"
	_ "image/jpeg" // the stored profile pictures
	_ "image/png"
	"sync"

	"github.com/Humbarrt/kicker/server/internal/protocol"
)

// Players' pictures on color displays (spec 12 §3.3): the profile picture, scaled to the size a
// display asks for (params img), as RGB565 big-endian, named by the first 8 hex digits of the
// sha256 of those bytes. A display that lacks one answers img_missing and gets it in pieces.

// PieceSize is the most picture bytes per img command (spec 01 §10).
const PieceSize = 600

// MaxPictureBytes is how much the cache keeps (spec 12 §3.3).
const MaxPictureBytes = 2 << 20

// RGB565 converts a picture to size×size RGB565 big-endian: the centred square, scaled with an
// area average (pictures only ever get smaller).
func RGB565(img image.Image, size int) []byte {
	b := img.Bounds()
	side := min(b.Dx(), b.Dy())
	x0, y0 := b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2
	out := make([]byte, 0, size*size*2)
	for y := 0; y < size; y++ {
		sy0, sy1 := y0+y*side/size, y0+(y+1)*side/size
		sy1 = max(sy1, sy0+1)
		for x := 0; x < size; x++ {
			sx0, sx1 := x0+x*side/size, x0+(x+1)*side/size
			sx1 = max(sx1, sx0+1)
			var r, g, bl, n uint64
			for yy := sy0; yy < sy1; yy++ {
				for xx := sx0; xx < sx1; xx++ {
					cr, cg, cb, _ := img.At(xx, yy).RGBA()
					r, g, bl, n = r+uint64(cr), g+uint64(cg), bl+uint64(cb), n+1
				}
			}
			r, g, bl = r/n>>8, g/n>>8, bl/n>>8 // 8 bit
			v := uint16(r>>3)<<11 | uint16(g>>2)<<5 | uint16(bl>>3)
			out = append(out, byte(v>>8), byte(v))
		}
	}
	return out
}

// PictureHash is a picture's name on the displays.
func PictureHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:4])
}

// Pieces are the img commands of a picture, then its img_end.
func Pieces(hash string, data []byte) ([]protocol.DisplayImg, protocol.DisplayImgEnd) {
	var out []protocol.DisplayImg
	for o := 0; o < len(data); o += PieceSize {
		end := min(o+PieceSize, len(data))
		out = append(out, protocol.DisplayImg{H: hash, O: o, Data: base64.StdEncoding.EncodeToString(data[o:end])})
	}
	return out, protocol.DisplayImgEnd{H: hash, CRC32: crc32.ChecksumIEEE(data)}
}

// pictures caches converted pictures, least recently used out first.
type pictures struct {
	load func(avatar string) ([]byte, error) // the stored picture file

	mu     sync.Mutex
	byKey  map[string]*list.Element // avatar/size → entry
	byHash map[string]*list.Element
	lru    *list.List // front = newest
	bytes  int
}

type picture struct {
	key, hash string
	data      []byte
}

func newPictures(load func(string) ([]byte, error)) *pictures {
	return &pictures{load: load, byKey: map[string]*list.Element{}, byHash: map[string]*list.Element{}, lru: list.New()}
}

// get converts (or finds) a player's picture at a size and returns its hash.
func (p *pictures) get(_ context.Context, avatar string, size int) (string, error) {
	key := fmt.Sprintf("%s/%d", avatar, size)
	p.mu.Lock()
	if e, ok := p.byKey[key]; ok {
		p.lru.MoveToFront(e)
		p.mu.Unlock()
		return e.Value.(*picture).hash, nil
	}
	p.mu.Unlock()
	if p.load == nil {
		return "", fmt.Errorf("no pictures")
	}
	raw, err := p.load(avatar)
	if err != nil {
		return "", err
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	data := RGB565(img, size)
	pic := &picture{key: key, hash: PictureHash(data), data: data}

	p.mu.Lock()
	defer p.mu.Unlock()
	if e, ok := p.byKey[key]; ok { // converted meanwhile
		return e.Value.(*picture).hash, nil
	}
	e := p.lru.PushFront(pic)
	p.byKey[key], p.byHash[pic.hash] = e, e
	p.bytes += len(data)
	for p.bytes > MaxPictureBytes && p.lru.Len() > 1 {
		old := p.lru.Back()
		op := old.Value.(*picture)
		p.lru.Remove(old)
		delete(p.byKey, op.key)
		if p.byHash[op.hash] == old {
			delete(p.byHash, op.hash)
		}
		p.bytes -= len(op.data)
	}
	return pic.hash, nil
}

// data is a converted picture by its hash; nil if it isn't cached (any more).
func (p *pictures) data(hash string) []byte {
	p.mu.Lock()
	defer p.mu.Unlock()
	if e, ok := p.byHash[hash]; ok {
		p.lru.MoveToFront(e)
		return e.Value.(*picture).data
	}
	return nil
}

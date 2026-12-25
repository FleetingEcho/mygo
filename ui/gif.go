package ui

import (
	"bytes"
	"errors"
	"image"
	"image/gif"
	"io"
	"time"

	"github.com/egoist/mygo/internal/scene"
)

// gifDecoder decodes an animated GIF's frames, each drawn over what the
// ones before it left, as their disposal says, into one picture.
type gifDecoder struct {
	g    *gif.GIF
	next int
	pic  *image.RGBA
	// saved is the picture before the last frame drew, for a frame that
	// disposes to the previous one; nil for one that does not.
	saved []byte
	// palette is the frame's colors, premultiplied.
	palette [256][4]byte
}

// NewGIFDecoder returns a decoder of an animated GIF's frames, for
// NewVideoPlayer, as browsers show them: a frame of 10 ms or less shows
// for 100 ms. The GIF decodes into memory at once, its frames' pixels a
// byte each, and each frame is drawn as it plays. A GIF that ends early,
// with no trailer or cut off in a frame, plays the frames it has whole,
// and a pixel past its frame's colors is black. A GIF whose logical
// screen holds more than 64 Mi pixels (a 256 MiB picture) is an error.
// The player's SetLoop, not the GIF's loop count, says whether it plays
// again.
func NewGIFDecoder(data []byte) (VideoDecoder, error) {
	// The decoder keeps an RGBA canvas of the logical screen's size,
	// and DecodeAll allocates each frame at its own size, which
	// image/gif keeps within the logical screen (a 0x0 one holds no
	// pixels). Refuse a screen past the PNG decoders' 256 MiB budget
	// before either is allocated.
	if cfg, err := gif.DecodeConfig(bytes.NewReader(data)); err == nil &&
		uint64(cfg.Width)*uint64(cfg.Height) > maxStreamPNGAllocation/4 {
		return nil, errors.New("ui: a GIF of an invalid size")
	}
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		whole := gifWholeFrames(data)
		if whole == nil {
			return nil, err
		}
		if g, err = gif.DecodeAll(bytes.NewReader(whole)); err != nil {
			return nil, err
		}
	}
	w, h := g.Config.Width, g.Config.Height
	if w == 0 || h == 0 {
		// No logical screen: the frames' bounds are the picture's.
		var r image.Rectangle
		for _, f := range g.Image {
			r = r.Union(f.Bounds())
		}
		w, h = r.Max.X, r.Max.Y
	}
	return &gifDecoder{g: g, pic: image.NewRGBA(image.Rect(0, 0, w, h))}, nil
}

// gifWholeFrames returns a GIF's data up to the end of its last whole
// frame, with the trailer, and its color tables filled out to 256 colors
// with black, or nil if it has no whole frame. Image/gif decodes none of a
// GIF that ends early, or whose pixels point past its colors, where
// browsers show what came, and Chrome draws those pixels black.
func gifWholeFrames(data []byte) []byte {
	if len(data) < 13 {
		return nil
	}
	out := append([]byte(nil), data[:13]...)
	// table copies the color table at i, if the flags at out[f] say there
	// is one, and returns where it ends, or -1.
	table := func(f, i int) int {
		if out[f]&0x80 == 0 {
			return i
		}
		n := 3 << (out[f]&7 + 1)
		if i+n > len(data) {
			return -1
		}
		out[f] |= 7
		out = append(out, data[i:i+n]...)
		out = append(out, make([]byte, 3*256-n)...)
		return i + n
	}
	// subBlocks returns where the sub-blocks from i end, or -1.
	subBlocks := func(i int) int {
		for i < len(data) {
			n := int(data[i])
			i++
			if n == 0 {
				return i
			}
			i += n
		}
		return -1
	}
	// The header and logical screen, and the global color table.
	i := table(10, 13)
	end := -1
	for i >= 0 && i < len(data) {
		switch data[i] {
		case 0x21: // an extension: its label, then sub-blocks
			j := subBlocks(i + 2)
			if j >= 0 {
				out = append(out, data[i:j]...)
			}
			i = j
		case 0x2c: // a frame: its descriptor, color table, LZW code size, then sub-blocks
			if i+10 > len(data) {
				i = -1
				break
			}
			out = append(out, data[i:i+10]...)
			j := table(len(out)-1, i+10)
			if j < 0 {
				i = -1
				break
			}
			if i = subBlocks(j + 1); i >= 0 {
				out = append(out, data[j:i]...)
				end = len(out)
			}
		default:
			i = -1
		}
	}
	if end < 0 {
		return nil
	}
	return append(out[:end:end], 0x3b)
}

func (d *gifDecoder) Next() (VideoFrame, error) {
	g := d.g
	i := d.next
	if i >= len(g.Image) {
		return VideoFrame{}, io.EOF
	}
	if i > 0 {
		d.dispose(i - 1)
	}
	if gifDisposal(g, i) == gif.DisposalPrevious {
		d.saved = append(d.saved[:0], d.pic.Pix...)
	}
	d.draw(g.Image[i])
	d.next++
	return VideoFrame{Image: d.pic, Duration: gifDelay(g, i)}, nil
}

// gifDelay is how long frame i shows: 100 ms for 10 ms or less.
func gifDelay(g *gif.GIF, i int) time.Duration {
	if i < len(g.Delay) && g.Delay[i] > 1 {
		return time.Duration(g.Delay[i]) * 10 * time.Millisecond
	}
	return 100 * time.Millisecond
}

// Duration is the length of the animation, for the player's Duration.
func (d *gifDecoder) Duration() time.Duration {
	var t time.Duration
	for i := range d.g.Image {
		t += gifDelay(d.g, i)
	}
	return t
}

func (d *gifDecoder) Rewind() error {
	d.next = 0
	clear(d.pic.Pix)
	return nil
}

// gifDisposal returns how frame i goes before the next draws.
func gifDisposal(g *gif.GIF, i int) byte {
	if i < len(g.Disposal) {
		return g.Disposal[i]
	}
	return 0
}

// dispose undoes frame i as its disposal says, before the next draws: it
// clears its bounds (DisposalBackground; browsers clear them to
// transparent rather than the background color), restores what was under
// it (DisposalPrevious), or leaves it.
func (d *gifDecoder) dispose(i int) {
	switch gifDisposal(d.g, i) {
	case gif.DisposalBackground:
		r := d.g.Image[i].Bounds().Intersect(d.pic.Rect)
		for y := r.Min.Y; y < r.Max.Y; y++ {
			clear(d.pic.Pix[d.pic.PixOffset(r.Min.X, y):d.pic.PixOffset(r.Max.X, y)])
		}
	case gif.DisposalPrevious:
		if d.saved != nil {
			copy(d.pic.Pix, d.saved)
		}
	}
}

// draw draws a frame over the picture: its transparent pixels leave what
// is under them.
func (d *gifDecoder) draw(f *image.Paletted) {
	for i, c := range f.Palette {
		r, g, b, a := c.RGBA()
		d.palette[i] = [4]byte{byte(r >> 8), byte(g >> 8), byte(b >> 8), byte(a >> 8)}
	}
	for i := len(f.Palette); i < len(d.palette); i++ {
		d.palette[i] = [4]byte{} // out of the palette: transparent
	}
	r := f.Rect.Intersect(d.pic.Rect)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		src := f.Pix[f.PixOffset(r.Min.X, y):f.PixOffset(r.Max.X, y)]
		dst := d.pic.Pix[d.pic.PixOffset(r.Min.X, y):]
		for x, idx := range src {
			c := d.palette[idx]
			if c[3] == 0 {
				continue
			}
			copy(dst[4*x:4*x+4], c[:])
		}
	}
}

const (
	// maxAnimatedPixels bounds the picture of an animated bitmap, which
	// each frame draws on the main thread, and maxAnimatedFrames the
	// bytes of all its frames, a byte a pixel.
	maxAnimatedPixels = 4 << 20
	maxAnimatedFrames = 64 << 20
)

// DecodeAnimatedGIF decodes an animated GIF to a bitmap that plays by
// itself, over and over, wherever it shows: with Image, or painted with
// Painter.Image, as a document's pictures are. ok is false for what does
// not play, which DecodeBitmap shows: a GIF of one frame, one too large
// to keep its frames (a picture of more than 4 Mi pixels, or frames of
// more than 64 Mi in all), and any other data.
//
//	b, ok := ui.DecodeAnimatedGIF(data)
//	if !ok {
//		b, err = ui.DecodeBitmap(data)
//	}
//
// A frame that comes due paints the elements showing the bitmap, running
// no binding and laying nothing out. Out of view it rests, and goes on
// from the same frame; while the desktop asks for less motion it stands
// still. For a video's controls, use NewGIFDecoder with a VideoPlayer. It
// may be called from any goroutine.
func DecodeAnimatedGIF(data []byte) (b *Bitmap, ok bool) {
	// Counted before any frame is decoded: a small file can hold many.
	if frames, pixels := gifFrames(data); frames < 2 || pixels > maxAnimatedFrames {
		return nil, false
	}
	w, h := int(data[6])|int(data[7])<<8, int(data[8])|int(data[9])<<8
	if w == 0 || h == 0 || w*h > maxAnimatedPixels {
		return nil, false
	}
	dec, err := NewGIFDecoder(data)
	if err != nil {
		return nil, false
	}
	d, isGIF := dec.(*gifDecoder)
	if !isGIF || len(d.g.Image) < 2 {
		return nil, false
	}
	first, err := d.Next()
	if err != nil {
		return nil, false
	}
	a := &gifAnimation{d: d, delay: first.Duration}
	b = &Bitmap{img: scene.NewImageRGBA(w, h, bytes.Clone(d.pic.Pix)), w: w, h: h, kept: true, frames: 4 * int64(w) * int64(h) * 2}
	for _, f := range d.g.Image {
		b.frames += int64(len(f.Pix))
	}
	b.animate = func(p *Painter) { a.paint(p, b) }
	return b, true
}

// gifAnimation plays a GIF in a bitmap, a frame at a time as it paints.
type gifAnimation struct {
	d *gifDecoder
	// due is when the frame shown goes, zero before it first shows, and
	// delay how long it stays.
	due   time.Time
	delay time.Duration
	// spare is what the frame before was drawn from, which a renderer may
	// still read while the next is made.
	spare []byte
}

// paint shows the next frame once it is due, one at a time however late,
// so that a bitmap back in view goes on where it was.
func (a *gifAnimation) paint(p *Painter, b *Bitmap) {
	if p.ReduceMotion() {
		a.due = time.Time{}
		return
	}
	now := p.Now()
	switch {
	case a.due.IsZero(), a.due.Sub(now) > a.delay: // or the clock went back
		a.due = now.Add(a.delay)
	case !now.Before(a.due):
		if a.d.next == len(a.d.g.Image) {
			_ = a.d.Rewind()
		}
		f, err := a.d.Next()
		if err != nil {
			b.animate = nil
			return
		}
		a.delay = f.Duration
		if a.due = a.due.Add(a.delay); !now.Before(a.due) {
			a.due = now.Add(a.delay)
		}
		pix := append(a.spare[:0], a.d.pic.Pix...)
		b.keepPixels()
		a.spare, b.img.Pix = b.img.Pix, pix
		b.img.Changed()
	}
	p.RepaintAfter(a.due.Sub(now))
}

// gifFrames returns how many whole frames a GIF holds and the pixels of
// all of them, reading none of them. It is 0 for other data.
func gifFrames(data []byte) (frames int, pixels int64) {
	if len(data) < 13 || !bytes.HasPrefix(data, []byte("GIF8")) {
		return 0, 0
	}
	table := func(flags byte) int {
		if flags&0x80 == 0 {
			return 0
		}
		return 3 << (flags&7 + 1)
	}
	i := 13 + table(data[10])
	for i < len(data) {
		var w, h int64
		switch data[i] {
		case 0x21: // an extension: its label, then sub-blocks
			i += 2
		case 0x2c: // a frame: its descriptor, color table, LZW code size, then sub-blocks
			if i+10 > len(data) {
				return frames, pixels
			}
			w, h = int64(data[i+5])|int64(data[i+6])<<8, int64(data[i+7])|int64(data[i+8])<<8
			i += 11 + table(data[i+9])
		default:
			return frames, pixels
		}
		for i < len(data) && data[i] != 0 {
			i += 1 + int(data[i])
		}
		if i >= len(data) {
			return frames, pixels
		}
		i++
		if w > 0 && h > 0 {
			frames++
			pixels += w * h
		}
	}
	return frames, pixels
}

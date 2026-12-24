package ui

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"runtime"
	"testing"
	"weak"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// stripesView shows bm at its size and 8 times smaller, from a level.
func stripesView(bm *Bitmap) func() {
	return func() {
		Row().Children(func() {
			Image(bm).Fit(FillBox).Style(style.Width(64), style.Height(64))
			Image(bm).Style(style.Width(100), style.Height(100))
		})
	}
}

// A bitmap NewBitmap made of an image the app decoded and lets go drops
// its pixels with ReleasePixelsWith, and keeps neither them nor the
// image: restore makes them again, which draw as before.
func TestReleasePixelsWithAnImageTheAppDecoded(t *testing.T) {
	bm := NewBitmap(stripedImage(512, 512, 4, 2)) // takes its pixels without a copy
	tt := NewTester(stripesView(bm), 200, 100)
	want := cloneImage(tt.Image())
	gone := weak.Make(&bm.img.Pix[0])
	restores := 0
	bm.ReleasePixelsWith(func() (image.Image, error) {
		restores++
		return stripedImage(512, 512, 4, 2), nil
	})
	if bm.img.Pix != nil {
		t.Error("the bitmap kept its pixels")
	}
	for range 3 {
		runtime.GC()
	}
	if gone.Value() != nil {
		t.Error("the pixels of the image it was made of are still in memory")
	}
	if got := tt.Image(); !bytes.Equal(want.Pix, got.Pix) {
		t.Fatal("a bitmap released with a restore draws other pixels")
	}
	if restores == 0 {
		t.Error("the CPU renderer drew without restoring the pixels")
	}
	bm.img.Uploaded()
	if bm.img.Pix != nil {
		t.Error("the pixels did not go again after the upload")
	}

	// Update gives it a picture of its own, which it keeps from then on.
	next := stripedImage(512, 512, 4, 3)
	bm.Update(next)
	n := restores
	tt.Frame()
	if restores != n {
		t.Error("an updated bitmap restored the old picture")
	}
	bm.ReleasePixelsWith(func() (image.Image, error) { return next, nil })
	if bm.img.Pix == nil || bm.img.Restore != nil {
		t.Error("an updated bitmap dropped its pixels")
	}
}

// A bitmap DecodeBitmapScaled made drops its pixels with
// ReleasePixelsWith, whose restore decodes the whole image again: the
// bitmap shrinks it to its size, to the same pixels.
func TestReleasePixelsWithAScaledDecode(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, stripedImage(1024, 600, 3, 1)); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	bm, err := DecodeBitmapScaled(data, 256)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := bm.Size(); w != 256 || h != 150 {
		t.Fatalf("scaled to %d×%d", w, h)
	}
	want := cloneImage(NewTester(stripesView(bm), 200, 100).Image())
	pix := append([]byte(nil), bm.img.Pix...)

	bm.ReleasePixelsWith(func() (image.Image, error) {
		return png.Decode(bytes.NewReader(data))
	})
	if bm.img.Pix != nil {
		t.Fatal("the bitmap kept its pixels")
	}
	if got := bm.img.Pixels(); !bytes.Equal(got, pix) {
		t.Error("the whole image decoded again does not shrink to the bitmap's pixels")
	}
	bm.img.Uploaded()
	if got := NewTester(stripesView(bm), 200, 100).Image(); !bytes.Equal(want.Pix, got.Pix) {
		t.Fatal("a released scaled bitmap draws other pixels")
	}
}

// A restore that fails, returns nothing, or returns an image of another
// shape or smaller gives no pixels for that time, and the next try asks
// again.
func TestReleasePixelsWithARestoreThatFails(t *testing.T) {
	for _, tc := range []struct {
		name string
		img  image.Image
		err  error
	}{
		{"error", nil, errors.New("gone")},
		{"no image", nil, nil},
		{"another shape", stripedImage(200, 100, 2, 0), nil},
		{"smaller", stripedImage(50, 50, 2, 0), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bm := NewBitmap(stripedImage(100, 100, 2, 0))
			tries := 0
			bm.ReleasePixelsWith(func() (image.Image, error) {
				tries++
				return tc.img, tc.err
			})
			if pix := bm.img.Pixels(); pix != nil {
				t.Errorf("%d bytes of pixels", len(pix))
			}
			bm.img.Pixels()
			if tries != 2 {
				t.Errorf("restore ran %d times for 2 tries", tries)
			}
		})
	}
	// Larger by the same shape to a pixel is shrunk to fit.
	bm := NewBitmap(stripedImage(100, 33, 2, 0))
	bm.ReleasePixelsWith(func() (image.Image, error) { return stripedImage(1000, 335, 20, 0), nil })
	if pix := bm.img.Pixels(); len(pix) != 4*100*33 {
		t.Errorf("%d bytes of pixels for 100×33", len(pix))
	}
}

// A canvas's bitmap keeps its pixels, which its scene draws, and a nil
// restore changes nothing.
func TestReleasePixelsWithLeavesWhatItCannot(t *testing.T) {
	cv := NewCanvas(8, 8)
	cv.Bitmap().ReleasePixelsWith(func() (image.Image, error) { return stripedImage(8, 8, 1, 0), nil })
	if cv.Bitmap().img.Restore != nil {
		t.Error("a canvas's bitmap dropped its pixels")
	}
	bm := NewBitmap(stripedImage(8, 8, 1, 0))
	bm.ReleasePixelsWith(nil)
	if bm.img.Pix == nil || bm.img.Restore != nil {
		t.Error("a nil restore dropped the pixels")
	}
}

// Image gives the picture of a scaled bitmap, for a copy it is made again from
// once its pixels went.
func TestBitmapImageMakesACopyToRestoreFrom(t *testing.T) {
	var whole, small bytes.Buffer
	if err := png.Encode(&whole, stripedImage(1024, 600, 3, 1)); err != nil {
		t.Fatal(err)
	}
	bm, err := DecodeBitmapScaled(whole.Bytes(), 256)
	if err != nil {
		t.Fatal(err)
	}
	img := bm.Image()
	if img == nil || img.Bounds() != image.Rect(0, 0, 256, 150) {
		t.Fatalf("the picture is %v", img)
	}
	if err := png.Encode(&small, img); err != nil {
		t.Fatal(err)
	}
	pix := append([]byte(nil), bm.img.Pix...)
	bm.ReleasePixelsWith(func() (image.Image, error) { return png.Decode(bytes.NewReader(small.Bytes())) })
	if bm.img.Pix != nil {
		t.Fatal("the bitmap kept its pixels")
	}
	if got := bm.Image().(*image.RGBA); !bytes.Equal(got.Pix, pix) {
		t.Error("the copy makes other pixels")
	}
	if NewCanvas(8, 8).Bitmap().Image() != nil {
		t.Error("a canvas has a picture in memory")
	}
}

// Shrinking a decoded picture a few rows at a time makes the same pixels as
// converting all of it first.
func TestShrinkDecodedMatchesShrinkImage(t *testing.T) {
	photo := image.NewYCbCr(image.Rect(0, 0, 701, 403), image.YCbCrSubsampleRatio420)
	for i := range photo.Y {
		photo.Y[i] = byte(i * 7)
	}
	for i := range photo.Cb {
		photo.Cb[i], photo.Cr[i] = byte(i*3), byte(i*5)
	}
	clear := image.NewNRGBA(image.Rect(0, 0, 300, 512))
	for i := range clear.Pix {
		clear.Pix[i] = byte(i * 11)
	}
	images := map[string]image.Image{
		"photo": photo, "part of a photo": photo.SubImage(image.Rect(32, 16, 640, 390)),
		"see-through": clear, "RGBA": stripedImage(640, 480, 3, 1),
	}
	for name, img := range images {
		for _, side := range []int{0, 1, 97, 256, 511, 4000} {
			want, got := shrinkImage(scene.NewImage(img), side), shrinkDecoded(img, side)
			if want.W != got.W || want.H != got.H || !bytes.Equal(want.Pix, got.Pix) {
				t.Errorf("%s to %d: %d×%d, want %d×%d, or other pixels", name, side, got.W, got.H, want.W, want.H)
			}
		}
	}
}

// A large photo costs little more than its decoder makes to shrink.
func TestDecodeBitmapScaledNeverHoldsTheWholePicture(t *testing.T) {
	photo := image.NewYCbCr(image.Rect(0, 0, 3000, 2000), image.YCbCrSubsampleRatio420)
	var from, to runtime.MemStats
	runtime.ReadMemStats(&from)
	shrinkDecoded(photo, 500)
	runtime.ReadMemStats(&to)
	if took := to.TotalAlloc - from.TotalAlloc; took > 3000*2000*4/8 {
		t.Errorf("shrinking took %d KB, and the picture has %d", took>>10, 3000*2000*4>>10)
	}
}

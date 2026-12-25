package main

import (
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
)

func pngOf(w, h int) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func write(t *testing.T, file string, data []byte) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

// Pictures are read under the document's folder alone, but for those the user
// picked.
func TestPicturesOfTheFolder(t *testing.T) {
	top := t.TempDir()
	dir := filepath.Join(top, "doc")
	write(t, filepath.Join(dir, "a b.png"), pngOf(12, 8))
	write(t, filepath.Join(dir, "图片 (1)#.png"), pngOf(12, 8))
	write(t, filepath.Join(dir, "deep", "er", "wiki.png"), pngOf(12, 8))
	write(t, filepath.Join(dir, "d.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect width="10" height="10"/></svg>`))
	write(t, filepath.Join(dir, "bad.png"), []byte("not a picture"))
	outside := write(t, filepath.Join(top, "out.png"), pngOf(12, 8))
	linked := os.Symlink(outside, filepath.Join(dir, "link.png")) == nil
	h := newHome(filepath.Join(dir, "x.md"), "")
	for src, want := range map[string]bool{
		"a%20b.png": true, "./a%20b.png": true, "a b.png": true, address("图片 (1)#.png"): true, "d.svg": true,
		"wiki:wiki.png|300": true, "wiki:deep/er/wiki.png": true, "wiki:none.png": false, "wiki:../out.png": false,
		"bad.png": false, "none.png": false, "../out.png": false, "deep": false, "link.png": false,
		addressOf(dir, outside): false, addressOf(top, filepath.Join(dir, "a b.png")): false,
		"https://example.org/a.png": false, "//example.org/a.png": false, "data:image/png;base64,AAAA": false, "": false,
	} {
		if src == "link.png" && !linked {
			continue
		}
		if got, err := h.load(src); (err == nil && got != nil) != want {
			t.Errorf("load(%q) = %v, %v", src, got, err)
		}
	}
	h.pick(outside)
	if _, err := h.load(addressOf(dir, outside)); err != nil {
		t.Errorf("one the user picked: %v", err)
	}
}

func editorTester(t *testing.T, f file, publish func(file)) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			editor(f, publish, func(bool) {})
		})
	}, 1000, 720)
	tt.Frame()
	return tt
}

// Every picture shows, however many, and opening edits nothing.
func TestOpeningShowsPictures(t *testing.T) {
	dir := t.TempDir()
	source := "![one](one.png)\n\nText\n"
	write(t, filepath.Join(dir, "one.png"), pngOf(400, 300))
	for range 20 {
		source += "\n![one](one.png)\n"
	}
	p := write(t, filepath.Join(dir, "x.md"), []byte(source))
	in, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	f, err := readFile(in)
	in.Close()
	if err != nil {
		t.Fatal(err)
	}
	h := newHome(p, "")
	f.home = h
	tt := editorTester(t, f, func(file) { t.Error("showing pictures marked the document edited") })
	defer tt.Close()
	wait.Until(t, "the picture", func() bool {
		tt.Frame()
		r, ok := h.doc.AttachmentRect(0)
		return ok && r.W == 400 && r.H == 300
	})
}

func TestPickedPicture(t *testing.T) {
	dir := t.TempDir()
	h := newHome(filepath.Join(dir, "x.md"), "")
	out := write(t, filepath.Join(t.TempDir(), "p.png"), pngOf(3, 3))
	s := mdeditor.ImageSettings{CopyDropped: true}
	if got, err := h.picture(t.Context(), out, s); err != nil || got.URL != "assets/p.png" {
		t.Errorf("copied: %+v, %v", got, err)
	}
	if got, err := h.picture(t.Context(), filepath.Join(dir, "assets", "p.png"), s); err != nil || got.URL != "assets/p.png" {
		t.Errorf("in the folder: %+v, %v", got, err)
	}
	if got, err := h.picture(t.Context(), out, mdeditor.ImageSettings{}); err != nil || got.URL != addressOf(dir, out) {
		t.Errorf("linked: %+v, %v", got, err)
	}
	if _, err := h.picture(t.Context(), write(t, filepath.Join(dir, "no.png"), []byte("x")), s); err == nil {
		t.Error("took what is no picture")
	}
}

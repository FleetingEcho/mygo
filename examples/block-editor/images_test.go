package main

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
)

func TestLocalPhoto(t *testing.T) {
	dir := t.TempDir()
	f, err := os.Create(filepath.Join(dir, "a b.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 12, 8))); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	source := "![local](a%20b.png)\n\n![outside](../a.png)\n\n![remote](https://example.org/a.png)\n"
	text := loadPhotos(dir, source)
	if text == nil || text.AttributesAt(0).Attachment == nil || text.AttributesAt(0).Attachment.Image == nil {
		t.Fatal("missing local photo")
	}
	for i, r := range text.Runs(0, text.Len()) {
		if a := r.Attributes.Attachment; i > 0 && a != nil && a.Image != nil {
			t.Fatal("loaded external image")
		}
	}
	b, err := mdeditor.NewBindingWithSource(mdeditor.NewRichDocument(*text), ui.NewTextBuffer(source))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := b.Snapshot()
	if err != nil || snap.String() != source {
		t.Fatalf("photo source %q, %v", snap.String(), err)
	}
}

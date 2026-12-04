//go:build !js

package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
	"github.com/egoist/mygo/ui/richtext"
)

func pngBytes(t *testing.T, shade uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 6))
	for x := range 8 {
		img.Set(x, 0, color.RGBA{shade, 0, 0, 255})
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// files names paths as the editor passes dropped files.
func files(paths ...string) []mdeditor.ImageFile {
	var out []mdeditor.ImageFile
	for _, p := range paths {
		out = append(out, mdeditor.ImageFile{Name: filepath.Base(p), Path: p})
	}
	return out
}

func writeFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// Dropping an image asks where it goes, proposes the assets folder next to the
// document, creates it, and links the copy relatively.
func TestDroppedImageIsCopiedIntoTheChosenFolder(t *testing.T) {
	base, elsewhere := t.TempDir(), t.TempDir()
	dropped := writeFile(t, elsewhere, "My Shot (1).png", pngBytes(t, 10))
	a := newApp()
	a.folder = base
	doc := a.docs[mdeditor.Notion]
	copyDropped(a)
	tt := ui.NewTester(a.view, 1000, 620)
	tt.Frame()
	if !tt.DropFiles(500, 300, dropped) {
		t.Fatal("the editor does not take dropped files")
	}
	tt.Frame()
	if _, ok := tt.Find("Copy into folder"); !ok {
		t.Fatalf("no dialog asks where the image goes: %q", tt.Texts())
	}
	if err := tt.Click("Add"); err != nil {
		t.Fatal(err)
	}
	want := "assets/My%20Shot%20%281%29.png"
	var found *richtext.Attachment
	wait.Until(t, "the image in the document", func() bool {
		tt.Frame()
		text := doc.Text()
		for _, run := range text.Runs(0, text.Len()) {
			if at := run.Attributes.Attachment; at != nil && strings.HasPrefix(at.URL, "assets/") {
				found = at
			}
		}
		return found != nil
	})
	if found.URL != want {
		t.Fatalf("link = %q, want %q", found.URL, want)
	}
	if _, err := os.Stat(filepath.Join(base, "assets", "My Shot (1).png")); err != nil {
		t.Fatalf("the copy is not in the folder: %v", err)
	}
	if !strings.Contains(doc.Markdown(), "assets/My%20Shot%20%281%29.png") {
		t.Fatalf("the Markdown does not link the copy:\n%s", doc.Markdown())
	}
}

func TestDroppingNonImagesAddsNothing(t *testing.T) {
	base := t.TempDir()
	text := writeFile(t, t.TempDir(), "notes.txt", []byte("hi"))
	a := newApp()
	a.folder = base
	tt := ui.NewTester(a.view, 1000, 620)
	tt.Frame()
	tt.DropFiles(500, 300, text)
	tt.Frame()
	if _, ok := tt.Find("Copy into folder"); ok {
		t.Fatal("a text file opened the image dialog")
	}
}

func TestStoreImagesNeverOverwritesAndReusesIdenticalFiles(t *testing.T) {
	base, src := t.TempDir(), t.TempDir()
	store := storeImages(base)
	first := writeFile(t, src, "a.png", pngBytes(t, 1))
	images, err := store(context.Background(), files(first), "assets")
	if err != nil || len(images) != 1 || images[0].URL != "assets/a.png" {
		t.Fatalf("first drop: %v %+v", err, images)
	}
	// The same picture again is the same file.
	images, err = store(context.Background(), files(first), "assets")
	if err != nil || images[0].URL != "assets/a.png" {
		t.Fatalf("same content: %v %+v", err, images)
	}
	// Another picture with the same name gets a number, and the first stays.
	other := writeFile(t, t.TempDir(), "a.png", pngBytes(t, 2))
	images, err = store(context.Background(), files(other), "assets")
	if err != nil || images[0].URL != "assets/a-1.png" {
		t.Fatalf("same name, other content: %v %+v", err, images)
	}
	got, _ := os.ReadFile(filepath.Join(base, "assets", "a.png"))
	if !bytes.Equal(got, pngBytes(t, 1)) {
		t.Fatal("the first file was overwritten")
	}
	entries, _ := os.ReadDir(filepath.Join(base, "assets"))
	if len(entries) != 2 {
		t.Fatalf("%d files in the folder, want 2", len(entries))
	}
}

func TestStoreImagesRefusesWhatItCannotPlace(t *testing.T) {
	base, src := t.TempDir(), t.TempDir()
	store := storeImages(base)
	good := writeFile(t, src, "good.png", pngBytes(t, 3))
	fake := writeFile(t, src, "fake.png", []byte("not a picture"))
	// A file where the folder should be.
	writeFile(t, base, "taken", []byte("x"))
	if _, err := store(context.Background(), files(good), "taken"); err == nil {
		t.Fatal("a file in the folder's place was accepted")
	}
	// One bad file in a drop adds none of them, and leaves no copy behind.
	if _, err := store(context.Background(), files(good, fake), "assets"); err == nil {
		t.Fatal("a file that is not an image was accepted")
	}
	if entries, _ := os.ReadDir(filepath.Join(base, "assets")); len(entries) != 0 {
		t.Fatalf("a failed drop left %d files behind", len(entries))
	}
	// An absolute folder outside the document works, and links by path.
	outside := filepath.Join(t.TempDir(), "pics")
	images, err := store(context.Background(), files(good), outside)
	if err != nil || images[0].URL != filepath.Join(outside, "good.png") {
		t.Fatalf("absolute folder: %v %+v", err, images)
	}
	if _, err := storeImages("")(context.Background(), files(good), "assets"); err == nil {
		t.Fatal("a relative folder without a document's folder was accepted")
	}
}

func TestSafeFileName(t *testing.T) {
	for in, want := range map[string]string{
		"photo.PNG":     "photo.png",
		"a/b:c*d.png":   "a-b-c-d.png",
		".hidden.png":   "hidden.png",
		"trailing. ":    "trailing",
		"  spaced .jpg": "spaced.jpg",
		".png":          "image.png",
		"":              "image",
	} {
		if got := safeFileName(in); got != want {
			t.Errorf("safeFileName(%q) = %q, want %q", in, got, want)
		}
	}
}

func clipboardOf(reps ...transfer.Representation) transfer.Data {
	return transfer.New(transfer.NewItem(reps...))
}

// A picture on the clipboard and no text, as after a screenshot, asks where it
// goes like a dropped one, and is stored under a name of its own.
func TestPastedPictureIsStoredInTheChosenFolder(t *testing.T) {
	base := t.TempDir()
	a := newApp()
	a.folder = base
	doc := a.docs[mdeditor.Notion]
	tt := ui.NewTester(a.view, 1000, 620)
	tt.Frame()
	if err := tt.Click("Markdown document"); err != nil {
		t.Fatal(err)
	}
	tt.SetClipboardData(clipboardOf(transfer.Bytes(transfer.PNG, pngBytes(t, 40))))
	before := doc.Text().String()
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	if _, ok := tt.Find("Copy into folder"); !ok {
		t.Fatalf("no dialog asks where the pasted picture goes: %q", tt.Texts())
	}
	if err := tt.Click("Add"); err != nil {
		t.Fatal(err)
	}
	wait.Until(t, "the picture in the folder", func() bool {
		tt.Frame()
		entries, _ := os.ReadDir(filepath.Join(base, "assets"))
		return len(entries) == 1
	})
	entries, _ := os.ReadDir(filepath.Join(base, "assets"))
	if name := entries[0].Name(); !strings.HasPrefix(name, "image-") || !strings.HasSuffix(name, ".png") {
		t.Fatalf("the pasted picture is named %q", name)
	}
	wait.Until(t, "the picture in the document", func() bool {
		tt.Frame()
		text := doc.Text()
		for _, run := range text.Runs(0, text.Len()) {
			if at := run.Attributes.Attachment; at != nil && strings.HasPrefix(at.URL, "assets/image-") {
				return true
			}
		}
		return false
	})
	if doc.Text().String() == before {
		t.Fatal("the document did not change")
	}
}

// Once the dialog is answered the next paste goes straight to the folder, and
// the same picture, named by its content, is one file however often pasted.
func TestPastingAgainAsksNothingAndKeepsOneFile(t *testing.T) {
	for _, remember := range []bool{true, false} {
		base := t.TempDir()
		a := newApp()
		a.folder = base
		doc := a.docs[mdeditor.Notion]
		tt := ui.NewTester(a.view, 1000, 620)
		tt.Frame()
		if err := tt.Click("Markdown document"); err != nil {
			t.Fatal(err)
		}
		pictures := func() (n int) {
			text := doc.Text()
			for _, run := range text.Runs(0, text.Len()) {
				if at := run.Attributes.Attachment; at != nil && strings.HasPrefix(at.URL, "assets/image-") {
					n += strings.Count(run.Text, string(richtext.ObjectReplacement))
				}
			}
			return n
		}
		paste := func(shade uint8) {
			tt.SetClipboardData(clipboardOf(transfer.Bytes(transfer.PNG, pngBytes(t, shade))))
			tt.Key(ui.Cmd, ui.KeyV)
			tt.Frame()
		}
		added := func(n int) {
			wait.Until(t, "the picture in the document", func() bool {
				tt.Frame()
				return pictures() == n
			})
		}
		paste(40)
		if !remember {
			label, ok := tt.Find("Don't ask again")
			if !ok {
				t.Fatal("no switch to be asked again")
			}
			// The switch is at the right end of its row, after its text.
			tt.ClickAt(label.X+label.W+12, label.Y+label.H/2)
		}
		if err := tt.Click("Add"); err != nil {
			t.Fatal(err)
		}
		added(1)
		paste(40)
		if _, asked := tt.Find("Copy into folder"); asked == remember {
			t.Fatalf("remember %v: asked again %v", remember, asked)
		}
		if !remember {
			if err := tt.Click("Add"); err != nil {
				t.Fatal(err)
			}
		}
		added(2)
		if entries, _ := os.ReadDir(filepath.Join(base, "assets")); len(entries) != 1 {
			t.Fatalf("the same picture twice made %d files", len(entries))
		}
		if !remember {
			continue
		}
		// With naming by content, another picture is another file.
		paste(41)
		added(3)
		if entries, _ := os.ReadDir(filepath.Join(base, "assets")); len(entries) != 2 {
			t.Fatalf("another picture made %d files in all", len(entries))
		}
		// A folder the images can no longer go in is asked about again.
		if err := os.RemoveAll(filepath.Join(base, "assets")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(base, "assets"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		paste(40)
		wait.Until(t, "the dialog again after a failure", func() bool {
			paste(40)
			_, asked := tt.Find("Copy into folder")
			return asked
		})
	}
}

// A paste that has text, as cells copied from a spreadsheet that also puts
// their picture on the clipboard, pastes the text.
func TestPasteWithTextAndPictureStaysText(t *testing.T) {
	a := newApp()
	a.folder = t.TempDir()
	a.preset = int(mdeditor.Simple)
	tt := ui.NewTester(a.view, 1000, 620)
	tt.Frame()
	if err := tt.Click("Markdown document"); err != nil {
		t.Fatal(err)
	}
	tt.SetClipboardData(clipboardOf(transfer.Bytes(transfer.Text, []byte("cells")), transfer.Bytes(transfer.PNG, pngBytes(t, 50))))
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	if _, ok := tt.Find("Copy into folder"); ok {
		t.Fatal("a paste with text opened the picture dialog")
	}
	if !strings.Contains(a.docs[mdeditor.Simple].Text().String(), "cells") {
		t.Fatal("the text was not pasted")
	}
}

// Beside the source the preview is read-only: a picture pasted there is not
// taken.
func TestPastedPictureIsRefusedInThePreview(t *testing.T) {
	a := newApp()
	a.folder = t.TempDir()
	a.split = true
	tt := ui.NewTester(a.view, 1200, 760)
	tt.Frame()
	if err := tt.Click("Markdown document"); err != nil {
		t.Fatal(err)
	}
	tt.SetClipboardData(clipboardOf(transfer.Bytes(transfer.PNG, pngBytes(t, 60))))
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	if _, ok := tt.Find("Copy into folder"); ok {
		t.Fatal("the read-only preview took a picture")
	}
}

// The dialog proposes the full path, so that where the images go is in front
// of the user, with the caret after it: what is typed continues the path.
func TestImageDialogShowsTheFullPathWithTheCaretAtTheEnd(t *testing.T) {
	base := t.TempDir()
	dropped := writeFile(t, t.TempDir(), "shot.png", pngBytes(t, 70))
	a := newApp()
	a.folder = base
	copyDropped(a)
	tt := ui.NewTester(a.view, 1000, 620)
	tt.Frame()
	tt.DropFiles(500, 300, dropped)
	tt.Frame()
	want := filepath.Join(base, "assets")
	tt.Type("2")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	if got := tt.Clipboard(); got != want+"2" {
		t.Fatalf("the folder field holds %q, want the full path %q with what was typed after it", got, want+"2")
	}
	if err := tt.Click("Add"); err != nil {
		t.Fatal(err)
	}
	wait.Until(t, "the picture in the folder typed after the path", func() bool {
		tt.Frame()
		_, err := os.Stat(filepath.Join(base, "assets2", "shot.png"))
		return err == nil
	})
}

func TestImageBytesFindsTheFileAnImageNames(t *testing.T) {
	base := t.TempDir()
	if err := os.MkdirAll(filepath.Join(base, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	data := pngBytes(t, 80)
	writeFile(t, filepath.Join(base, "assets"), "My Shot.png", data)
	for name, link := range map[string]string{
		"relative and escaped": "assets/My%20Shot.png",
		"relative":             "assets/My Shot.png",
		"absolute":             filepath.Join(base, "assets", "My Shot.png"),
	} {
		got, err := imageBytes(base, nil, link)
		if err != nil || !bytes.Equal(got, data) {
			t.Errorf("%s: %v, %d bytes", name, err, len(got))
		}
	}
	fetched := ""
	got, err := imageBytes(base, func(u string) ([]byte, error) { fetched = u; return data, nil }, "https://example.com/a.png")
	if err != nil || fetched != "https://example.com/a.png" || !bytes.Equal(got, data) {
		t.Errorf("web address: %v, fetched %q", err, fetched)
	}
	for name, link := range map[string]string{"no file": "", "missing": "assets/none.png", "folder": "assets"} {
		if _, err := imageBytes(base, nil, link); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := imageBytes("", nil, "assets/x.png"); err == nil {
		t.Error("a relative link without a document's folder was read")
	}
}

func TestDownloadNameKeepsAnExtension(t *testing.T) {
	png, jpeg := pngBytes(t, 1), []byte{0xff, 0xd8, 0xff, 0xe0, 0, 0x10, 'J', 'F', 'I', 'F', 0}
	for _, c := range []struct {
		image mdeditor.Image
		data  []byte
		want  string
	}{
		{mdeditor.Image{Name: "shot", URL: "assets/My%20Shot.PNG"}, png, "My Shot.png"},
		{mdeditor.Image{Name: "badge", URL: "https://img.shields.io/badge/a-b"}, []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), "badge.svg"},
		{mdeditor.Image{Name: "photo", URL: ""}, jpeg, "photo.jpg"},
		{mdeditor.Image{Name: "", URL: ""}, png, "image.png"},
		{mdeditor.Image{Name: "a/b:c", URL: "https://x.dev/pic?id=3"}, png, "a-b-c.png"},
	} {
		if got := downloadName(c.image, c.data); got != c.want {
			t.Errorf("downloadName(%+v) = %q, want %q", c.image, got, c.want)
		}
	}
}

// An image given another address in the editor's settings is shown as one
// again, and undo goes back past that.
func TestImageAtANewAddressIsPaintedAgain(t *testing.T) {
	a := newApp()
	a.folder = t.TempDir()
	doc := a.docs[mdeditor.Notion]
	doc.SetMarkdown("![one](one.png)")
	tt := ui.NewTester(a.view, 1000, 620)
	tt.Frame()
	picture := func() *richtext.Attachment { return doc.Text().AttributesAt(0).Attachment }
	attrs := doc.Text().AttributesAt(0)
	moved := *attrs.Attachment
	moved.URL, moved.Image, moved.Draw, moved.Data = "two.png", nil, nil, nil
	attrs.Attachment = &moved
	doc.Edit(func(e *richtext.Edit) { e.ReplaceString(0, 1, string(richtext.ObjectReplacement), attrs) })
	tt.Frame()
	tt.Frame()
	if got := picture(); got.URL != "two.png" || got.Draw == nil {
		t.Fatalf("the image at its new address is not painted: %+v", got)
	}
	for range 4 {
		if picture().URL == "one.png" {
			return
		}
		doc.Undo()
		tt.Frame()
	}
	t.Fatalf("undo stays at %q", picture().URL)
}

// copyDropped has dropped files copied, which is not how a project starts.
func copyDropped(a *app) {
	for _, doc := range a.docs {
		doc.SetImageSettings(mdeditor.ImageSettings{CopyDropped: true, NameByContent: true})
	}
}

//go:build !js

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// TestDroppedFilesAreNamedWhereTheyAre drops, and pastes as copied files, an
// image and an archive: the document names them where they are, under its
// folder or not, asking nothing and copying nothing.
func TestDroppedFilesAreNamedWhereTheyAre(t *testing.T) {
	for _, how := range []string{"drop", "paste"} {
		t.Run(how, func(t *testing.T) {
			project, elsewhere := t.TempDir(), t.TempDir()
			if err := os.Mkdir(filepath.Join(project, "my pics"), 0o755); err != nil {
				t.Fatal(err)
			}
			inside := writeFile(t, filepath.Join(project, "my pics"), "a.png", pngBytes(t, 10))
			outside := writeFile(t, elsewhere, "tool (1).bin", []byte{0, 1, 2})
			a := newApp()
			a.folder = project
			doc := a.docs[a.preset]
			tt := ui.NewTester(a.view, 1000, 620)
			tt.Frame()
			if how == "drop" {
				tt.DropFiles(500, 300, inside, outside)
			} else {
				if err := tt.Click("Markdown document"); err != nil {
					t.Fatal(err)
				}
				data, err := transfer.FileData(inside, outside)
				if err != nil {
					t.Fatal(err)
				}
				tt.SetClipboardData(data)
				tt.Key(ui.Cmd, ui.KeyV)
			}
			link := "[tool (1).bin](" + imageLink(project, outside) + ")"
			wait.Until(t, "both in the document", func() bool {
				tt.Frame()
				return strings.Contains(doc.Markdown(), link)
			})
			if got := doc.Markdown(); !strings.Contains(got, "![a](my%20pics/a.png)") || strings.Index(got, "![a]") > strings.Index(got, link) {
				t.Errorf("Markdown = %s", got)
			}
			if !strings.HasSuffix(link, "tool%20%281%29.bin)") {
				t.Errorf("the address is not escaped: %s", link)
			}
			if _, asked := tt.Find("Copy into folder"); asked {
				t.Error("asked where to copy files that stay where they are")
			}
			if _, err := os.Stat(filepath.Join(project, "assets")); err == nil {
				t.Error("made a folder for them")
			}
			// What the document names is found again from its text alone.
			if path, err := localPath(project, imageLink(project, outside)); err != nil || path != outside {
				t.Errorf("the link leads to %q, %v", path, err)
			}
			if data, err := fetchImage(project, "my%20pics/a.png"); err != nil || len(data) == 0 {
				t.Errorf("the picture is not read back: %v", err)
			}
		})
	}
}

// TestDroppedFileIsCopiedWhenAskedTo copies an archive into the folder the
// dialog asks about, without overwriting.
func TestDroppedFileIsCopiedWhenAskedTo(t *testing.T) {
	project := t.TempDir()
	dropped := writeFile(t, t.TempDir(), "data.bin", []byte("new"))
	if err := os.Mkdir(filepath.Join(project, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(project, "assets"), "data.bin", []byte("old"))
	a := newApp()
	a.folder = project
	copyDropped(a)
	doc := a.docs[a.preset]
	tt := ui.NewTester(a.view, 1000, 620)
	tt.Frame()
	tt.DropFiles(500, 300, dropped)
	tt.Frame()
	if _, ok := tt.Find("Add 1 files"); !ok {
		t.Fatalf("no dialog: %q", tt.Texts())
	}
	if err := tt.Click("Add"); err != nil {
		t.Fatal(err)
	}
	wait.Until(t, "the link to the copy", func() bool {
		tt.Frame()
		return strings.Contains(doc.Markdown(), "[data-1.bin](assets/data-1.bin)")
	})
	if got, err := os.ReadFile(filepath.Join(project, "assets", "data.bin")); err != nil || string(got) != "old" {
		t.Errorf("the file there is %q, %v", got, err)
	}
}

func TestLocalPathStaysOnThisMachine(t *testing.T) {
	dir := t.TempDir()
	for _, link := range []string{`\\host\share\a.png`, "//host/share/a.png", "%5C%5Chost%5Ca", "", "#top", dir, "missing.bin"} {
		if path, err := localPath(dir, link); err == nil {
			t.Errorf("%q leads to %q", link, path)
		}
	}
}

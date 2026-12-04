//go:build !js

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
)

// TestDroppedMarkdownOpens drops a file on the editor, beside it, and on the
// source of the side by side view: it is shown, with the pictures and the
// settings of its folder.
func TestDroppedMarkdownOpens(t *testing.T) {
	for _, at := range []struct {
		name  string
		split bool
		x, y  float32
	}{
		{"editor", false, 500, 400},
		{"top bar", false, 700, 16},
		{"source pane", true, 200, 400},
		{"preview pane", true, 800, 400},
	} {
		t.Run(at.name, func(t *testing.T) {
			project := t.TempDir()
			if err := os.Mkdir(filepath.Join(project, "my pictures"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(project, "my pictures", "a.png"), pngBytes(t, 200), 0o644); err != nil {
				t.Fatal(err)
			}
			settings := mdeditor.ImageSettings{Folder: filepath.Join(project, "my pictures"), NameByContent: true}
			if err := saveImageSettings(project, settings); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(project, "Notes.MD")
			if err := os.WriteFile(path, []byte("\ufeff# From a file\n\n![a](my%20pictures/a.png)\n"), 0o644); err != nil {
				t.Fatal(err)
			}

			a := newApp()
			a.folder = t.TempDir()
			a.split = at.split
			a.images.fetch = fetchImage
			tt := ui.NewTester(a.view, 1000, 720)
			sample := a.docs[a.preset]
			tt.DropFiles(at.x, at.y, path)
			wait.Until(t, "the file to be shown with its picture", func() bool {
				tt.Frame()
				text := a.docs[a.preset].Text()
				for _, run := range text.Runs(0, text.Len()) {
					if image := run.Attributes.Attachment; image != nil {
						return image.Image != nil
					}
				}
				return false
			})
			doc := a.docs[a.preset]
			if doc == sample || !strings.HasPrefix(doc.Text().String(), "From a file") {
				t.Fatalf("shows %q", doc.Text().String())
			}
			if got := doc.Markdown(); !strings.Contains(got, "![a](my%20pictures/a.png)") {
				t.Errorf("Markdown = %q", got)
			}
			if got, ok := doc.ImageSettings(); !ok || got != settings {
				t.Errorf("settings = %+v, %v", got, ok)
			}
			if _, ok := a.docs[mdeditor.Simple].ImageSettings(); ok {
				t.Error("the other document has the settings of this project")
			}
			if at.split {
				if raw := a.bindings[a.preset].Buffer().String(); !strings.Contains(raw, "# From a file") {
					t.Errorf("source = %q", raw)
				}
			}
		})
	}
}

func TestOpeningWhatCannotBeRead(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "binary.md")
	if err := os.WriteFile(binary, []byte{0xff, 0xfe, 0}, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{binary, dir, filepath.Join(dir, "missing.md")} {
		if _, _, err := readMarkdown(path); err == nil {
			t.Errorf("%s was read", path)
		}
	}
}

// TestDroppedMarkdownAsksBeforeReplacing keeps the document unless the user
// says to replace it, and asks one question at a time.
func TestDroppedMarkdownAsksBeforeReplacing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.md")
	if err := os.WriteFile(path, []byte("From a file"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := newApp()
	questions := make(chan mygo.MessageOptions, 4)
	answers := make(chan bool)
	a.confirm = func(q mygo.MessageOptions) (bool, error) {
		questions <- q
		return <-answers, nil
	}
	tt := ui.NewTester(a.view, 1000, 720)
	sample := a.docs[a.preset]
	for _, replace := range []bool{false, true} {
		tt.DropFiles(500, 400, path)
		q := wait.For(t, "the question", questions)
		if q.Message != "Open “notes.md”?" || q.CancelButton != 1 || q.DefaultButton != 1 {
			t.Fatalf("question = %+v", q)
		}
		tt.DropFiles(500, 400, path)
		if a.docs[a.preset] != sample {
			t.Fatal("replaced before the answer")
		}
		answers <- replace
		wait.Until(t, "the answer to be taken", func() bool {
			tt.Frame()
			return !a.opening
		})
		if got := a.docs[a.preset] != sample; got != replace {
			t.Fatalf("replaced = %v, answered %v", got, replace)
		}
		if len(questions) != 0 {
			t.Fatal("asked again for a file dropped while asking")
		}
	}
	if q := replaceQuestion("zh-Hans", 1, path); q.Buttons[0] != "替换" {
		t.Errorf("Chinese question = %+v", q)
	}
}

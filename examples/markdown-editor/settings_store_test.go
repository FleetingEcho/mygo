//go:build !js

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
)

// Each project keeps its own settings of images, and an app started on it
// again has them.
func TestImageSettingsAreKeptForEachProject(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	open := func(folder string) (*app, *ui.Tester) {
		a := newApp()
		a.folder = folder
		tt := ui.NewTester(a.view, 1000, 700)
		tt.Frame()
		return a, tt
	}
	a, tt := open(first)
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	label, ok := tt.Find("Add without asking")
	if !ok {
		t.Fatalf("no switch: %q", tt.Texts())
	}
	tt.ClickAt(label.X+label.W+16, label.Y+label.H/2)
	if err := tt.Click("Done"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(first, settingsFile))
	if err != nil || !strings.Contains(string(data), `"folder": "assets"`) || !strings.Contains(string(data), `"addWithoutAsking": true`) {
		t.Fatalf("saved %q, %v", data, err)
	}
	for _, doc := range a.docs {
		if s, ok := doc.ImageSettings(); !ok || !s.AddWithoutAsking {
			t.Fatalf("a document of the project has %+v", s)
		}
	}
	again, _ := open(first)
	want := mdeditor.ImageSettings{Folder: filepath.Join(first, "assets"), NameByContent: true, AddWithoutAsking: true}
	if s, ok := again.docs[0].ImageSettings(); !ok || s != want {
		t.Fatalf("opened again: %+v", s)
	}
	other, _ := open(second)
	if s, ok := other.docs[0].ImageSettings(); ok {
		t.Fatalf("another project has %+v", s)
	}
}

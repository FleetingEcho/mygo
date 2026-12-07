package mdeditor

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/legacy/ui"
)

// translated returns every text of the editor changed to a marker, so that a
// text left in English shows in a frame.
func translated() Messages {
	m := DefaultMessages()
	v := reflect.ValueOf(&m).Elem()
	var mark func(reflect.Value)
	mark = func(v reflect.Value) {
		for i := range v.NumField() {
			switch f := v.Field(i); f.Kind() {
			case reflect.String:
				// Keep the verbs of formats, which the marker must not break.
				old := f.String()
				suffix := ""
				for _, verb := range []string{"%d", "%s"} {
					if strings.Contains(old, verb) {
						suffix = " " + verb
					}
				}
				f.SetString("⟦" + strings.TrimSpace(strings.NewReplacer("%d", "", "%s", "").Replace(old)) + "⟧" + suffix)
			case reflect.Struct:
				mark(f)
			}
		}
	}
	mark(v)
	for i := range m.Blocks {
		m.Blocks[i].Title = "⟦" + m.Blocks[i].Title + "⟧"
	}
	return m
}

func TestDefaultMessagesAreComplete(t *testing.T) {
	var check func(prefix string, v reflect.Value)
	check = func(prefix string, v reflect.Value) {
		for i := range v.NumField() {
			name := prefix + v.Type().Field(i).Name
			switch f := v.Field(i); f.Kind() {
			case reflect.String:
				if f.String() == "" {
					t.Errorf("DefaultMessages().%s is empty: an app that leaves it out shows nothing", name)
				}
			case reflect.Struct:
				check(name+".", f)
			case reflect.Slice:
				if f.Len() == 0 {
					t.Errorf("DefaultMessages().%s is empty", name)
				}
			}
		}
	}
	m := DefaultMessages()
	check("", reflect.ValueOf(&m).Elem())
}

// A translation that leaves fields out is English there, not blank, and the
// ones it sets win; the caller's Messages are not changed.
func TestPartialMessagesFallBackToEnglish(t *testing.T) {
	partial := Messages{Undo: "撤销"}
	got := partial.messages()
	if got.Undo != "撤销" || got.Redo != "Redo" || got.Colors.Gray != "Gray" || len(got.Blocks) == 0 {
		t.Fatalf("merged messages: Undo=%q Redo=%q Gray=%q blocks=%d", got.Undo, got.Redo, got.Colors.Gray, len(got.Blocks))
	}
	if partial.Redo != "" {
		t.Fatal("filling the defaults changed the caller's Messages")
	}
	if (*Messages)(nil).messages().Undo != "Undo" {
		t.Fatal("nil messages are not English")
	}
}

// With every text translated, no English is left in the editor's controls.
func TestEditorShowsTheAppsMessages(t *testing.T) {
	m := translated()
	doc := NewDocument("# Title\n\nBody text")
	tt := ui.NewTester(func(c *ui.Context) {
		Editor(c, doc, Options{Preset: Simple, Messages: &m, ImageStore: func(_ context.Context, _ []ImageFile, _ string) ([]Image, error) { return nil, nil }})
	}, 1000, 650)
	tt.Frame()
	for _, label := range []string{m.Undo, m.Redo, m.Bold, m.Italic, m.Link, m.AddImage} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("the control named %q is not in the toolbar", label)
		}
	}
	for _, english := range []string{"Undo", "Redo", "Bold", "Italic", "Add image", "Formatting"} {
		if _, ok := tt.Find(english); ok {
			t.Errorf("%q is still English in a translated editor", english)
		}
	}
}

func TestNotionSlashMenuUsesTranslatedBlocks(t *testing.T) {
	m := translated()
	doc := NewDocument("")
	tt := ui.NewTester(func(c *ui.Context) { Editor(c, doc, Options{Preset: Notion, Messages: &m}) }, 900, 600)
	tt.Frame()
	tt.Click(m.Document)
	tt.Type("/")
	tt.Frame()
	if _, ok := tt.Find(m.Blocks[0].Title); !ok {
		t.Fatalf("the slash menu does not list the translated blocks: %q", tt.Texts())
	}
	if _, ok := tt.Find("Heading 1"); ok {
		t.Fatal("the slash menu lists an English block")
	}
}

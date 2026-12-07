package editor

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestCommandPaletteRowClick(t *testing.T) {
	ct := newEditorTest(t, "", "[aaa] bbb")
	ct.run(CommandPalette)
	ct.typ("upper")
	ct.tt.Frame()
	if err := ct.tt.Click("Uppercase"); err != nil {
		t.Fatal(err)
	}
	ct.tt.Frame()
	ct.want("[AAA] bbb")
	if ct.st.ed.palette.open {
		t.Fatal("the palette stayed open")
	}
}

func TestRenamePrefillsAndEscapes(t *testing.T) {
	ct := newEditorTest(t, "", "foo|")
	var asked []RenameRequest
	ct.st.OnRename = func(r RenameRequest) { asked = append(asked, r) }
	ct.tt.Frame()
	ct.st.ShowRename(0, 3, "foo")
	ct.tt.Frame()
	ct.key(0, ui.KeyEscape)
	ct.tt.Frame()
	if ct.st.ed.rename.open || len(asked) != 0 || !ct.st.Focused() {
		t.Fatalf("after Escape: open %v, asked %v, focused %v", ct.st.ed.rename.open, asked, ct.st.Focused())
	}
}

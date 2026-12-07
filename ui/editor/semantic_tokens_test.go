package editor

import "testing"

func TestSemanticTokensOverrideLexerColor(t *testing.T) {
	ct := newEditorTest(t, "go", "var value = 1")
	line := ct.st.ed.view.line(0)
	before := ct.st.ed.rowKey(0, ct.st.ed.view.heights.geometry(0))
	ct.st.SemanticTokens = []SemanticToken{{Start: 4, End: 9, Kind: TokenFunction}}
	ct.st.Refresh()
	ct.tt.Frame()
	var colors runColors
	ct.st.ed.view.colorsOf(line, &colors)
	want := ct.st.ed.view.theme.TokenColor(TokenFunction)
	if got := colors.at(line.toDisp(5, false), ct.st.ed.view.theme.Text); got != want {
		t.Fatalf("semantic color = %v, want function color", got)
	}
	if after := ct.st.ed.rowKey(0, ct.st.ed.view.heights.geometry(0)); after == before {
		t.Fatal("the row does not paint again for its semantic colors")
	}
}

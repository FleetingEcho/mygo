package terminal

import (
	"fmt"

	"github.com/egoist/mygo/plugins/terminal/internal/vt"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// IconFont is a font of icons in Unicode's private use areas, as Nerd Fonts
// have them, for Font.Icons. NewIconFont makes one.
type IconFont struct {
	family string
	face   *sfnt.Font
}

// NewIconFont registers a TrueType or OpenType font of icons with the app, as
// ui.RegisterFont does under family, for terminals to draw the icons their own
// font lacks. The data must not change afterwards.
func NewIconFont(data []byte, family string) (*IconFont, error) {
	face, err := sfnt.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("terminal: icon font: %w", err)
	}
	if err := ui.RegisterFont(data, family); err != nil {
		return nil, err
	}
	return &IconFont{family: family, face: face}, nil
}

// iconBox is the outline of an icon at a size of 1, from the start of its
// advance and the baseline, y up.
type iconBox struct{ x0, y0, x1, y1 float32 }

// box returns the outline of r's icon, false without one.
func (f *IconFont) box(r rune) (iconBox, bool) {
	var buf sfnt.Buffer
	id, err := f.face.GlyphIndex(&buf, r)
	if err != nil || id == 0 {
		return iconBox{}, false
	}
	const em = 1024
	b, _, err := f.face.GlyphBounds(&buf, id, fixed.I(em), font.HintingNone)
	if err != nil || b.Empty() {
		return iconBox{}, false
	}
	at := func(v fixed.Int26_6) float32 { return float32(v) / 64 / em }
	return iconBox{at(b.Min.X), -at(b.Max.Y), at(b.Max.X), -at(b.Min.Y)}, true
}

// isIcon reports whether r is in a private use area.
func isIcon(r rune) bool {
	return r >= 0xe000 && r <= 0xf8ff || r >= 0xf0000 && r <= 0x10fffd
}

// blank reports whether nothing is written in a cell.
func blank(c vt.Cell) bool { return c.Codepoint == 0 || c.Codepoint == ' ' }

// iconPlace sizes and places an icon in a cell of cw by ch, as Herdr does: by
// its outline, centered, as tall as fits, and up to one and a half cells wide
// where the next cell is empty (spill), so that it does not touch what follows.
// It returns the font size, the glyph's origin from the left of the cell, and
// its baseline from the top.
func iconPlace(b iconBox, cw, ch float32, spill bool) (size, x, baseline float32) {
	w, h := b.x1-b.x0, b.y1-b.y0
	room := cw * 0.9
	if spill {
		room = 2 * cw * 0.75
	}
	size = min(room/w, ch*0.72/h)
	// A wider icon starts at its cell and goes on into the empty one.
	x = max((cw-w*size)/2, 0) - b.x0*size
	return size, x, (ch-h*size)/2 + b.y1*size
}

// addIcon adds the icon r in column x to the row, and reports false for one the
// terminal's own font has or the icon font lacks, which are text like any other.
func (v *view) addIcon(line *rowCache, r rune, x int, spill bool, c style.Color) bool {
	icons := v.font.icons
	if icons == nil {
		return false
	}
	b, ok := icons.box(r)
	if !ok {
		return false
	}
	text := []rune{r}
	f := v.fonts[0]
	f.Family = icons.family
	own, theirs := v.shape(text, 0, 1), ui.Shape(string(text), f)
	if len(own) != 1 || len(theirs) != 1 || own[0] != theirs[0] {
		return false
	}
	cw, ch := float32(v.cellW)/v.scale, float32(v.cellH)/v.scale
	size, left, baseline := iconPlace(b, cw, ch, spill)
	g := v.shape(text, 0, size/v.font.size)
	if len(g) != 1 {
		return false
	}
	run := line.nextRun(c, baseline-float32(v.baseline)/v.scale)
	glyph := g[0]
	glyph.X = float32(x)*cw + left
	run.glyphs, run.cols = append(run.glyphs, glyph), append(run.cols, int16(x))
	line.runs = append(line.runs, run)
	return true
}

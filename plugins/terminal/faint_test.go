package terminal

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// Faint text is half as strong, and stronger only where the minimum contrast
// asks for it.
func TestFaintKeepsTheMinimumContrast(t *testing.T) {
	paper, ink, gray := style.Hex("#eeeeee"), style.Hex("#262626"), style.Hex("#767676")
	if a := faintAlpha(gray, paper, 1); a != 0.5 {
		t.Errorf("without a minimum it keeps %v", a)
	}
	if a := faintAlpha(style.Hex("#ffffff"), style.Hex("#000000"), 3); a != 0.5 {
		t.Errorf("text that is clear enough keeps %v", a)
	}
	for _, fg := range []style.Color{ink, gray} {
		a := faintAlpha(fg, paper, 3)
		if got := contrast(luminance(paper.Mix(fg, a)), luminance(paper)); got < 3 || a > 1 {
			t.Errorf("%v keeps %v, contrast %.2f", fg, a, got)
		}
	}
}

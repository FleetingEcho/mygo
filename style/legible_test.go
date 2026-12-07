package style

import "testing"

func TestLegibleText(t *testing.T) {
	white, black := RGB(255, 255, 255), RGB(0, 0, 0)
	blue := RGB(0, 0, 160)
	if got := white.LegibleText(blue); got != blue {
		t.Errorf("a dark blue on white became %v", got)
	}
	if got := white.LegibleText(RGB(240, 240, 120)); got != black {
		t.Errorf("a pale yellow on white became %v", got)
	}
	if got := black.LegibleText(blue); got != white {
		t.Errorf("a dark blue on black became %v", got)
	}
}

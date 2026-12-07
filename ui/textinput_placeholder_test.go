package ui

import (
	"fmt"
	"math"
	"testing"

	"github.com/egoist/mygo/style"
)

// A placeholder in a font of other metrics than the empty text's, as CJK,
// shows centered in a one-line input, on the baseline typed text takes.
func TestPlaceholderInkIsCentered(t *testing.T) {
	red := style.RGB(255, 0, 0)
	for _, scale := range []float32{1, 2, 3} {
		t.Run(fmt.Sprint(scale), func(t *testing.T) {
			tt := NewTester(func() {
				Column().Style(style.Align(style.Start), style.Padding(10)).Children(func() {
					TextInput(NewSignal("")).Placeholder("搜索提交哈希、提交说明或作者").Label("in").
						Style(style.Width(260), style.Height(40), style.PlaceholderColor(red))
				})
			}, 300, 100)
			tt.SetScale(scale)
			tt.Frame()
			r, _ := tt.Find("in")
			img := tt.Image()
			lo, hi, ink := math.Inf(1), math.Inf(-1), 0
			for y := int(r.Y * scale); y < int((r.Y+r.H)*scale); y++ {
				for x := int(r.X * scale); x < int((r.X+r.W)*scale); x++ {
					if c := img.RGBAAt(x, y); c.R > 200 && c.G < 120 && c.B < 120 {
						lo, hi, ink = min(lo, float64(y)), max(hi, float64(y)), ink+1
					}
				}
			}
			if ink == 0 {
				t.Fatal("no placeholder drawn")
			}
			got, want := (lo+hi+1)/2, float64((r.Y+r.H/2)*scale)
			if math.Abs(got-want) > 1.5 {
				t.Fatalf("the ink's middle is at %.1f, the input's at %.1f (ink %v..%v)", got, want, lo, hi)
			}
		})
	}
}

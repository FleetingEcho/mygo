package ui

import "testing"

func TestAfterFrame(t *testing.T) {
	on := NewSignal(true)
	runs := 0
	tt := NewTester(func() {
		Show(on, func() {
			var box Element
			box = Box().Label("box")
			width := NewSignal(float32(0))
			Textf("%v", width)
			AfterFrame(func() {
				runs++
				width.Set(box.Bounds().W)
			})
		})
	}, 200, 100)
	tt.Frame()
	if runs == 0 || !tt.HasText("200") {
		t.Fatalf("runs %d, texts %v", runs, tt.Texts())
	}
	tt.Frame()
	if tt.FrameRequested() {
		t.Error("a value that stays makes no frame")
	}
	on.Set(false)
	tt.Frame()
	n := runs
	tt.Resize(300, 100)
	if runs != n || len(framedHooks) != 0 {
		t.Errorf("a hook that left ran %d times more, %d windows kept", runs-n, len(framedHooks))
	}
}

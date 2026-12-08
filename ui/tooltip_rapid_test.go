package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

func TestTooltipRequiresOwnHoverDelayAfterChangingButtons(t *testing.T) {
	tt := NewTester(func() {
		Column().Children(func() {
			Row().Style(style.Width(360), style.Height(40), style.Gap(8)).Children(func() {
				Button("First").Label("First").Tooltip("First tip").OnClick(func() {})
				Button("Second").Label("Second").Tooltip("Second tip").OnClick(func() {})
			})
		})
	}, 500, 200)
	t.Cleanup(tt.Close)
	tt.Frame()
	if err := tt.Hover("First"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText("First tip") {
		t.Fatal("the first button did not show its tip")
	}
	if err := tt.Hover("Second"); err != nil {
		t.Fatal(err)
	}
	// A different hover target starts its own delay: it must not inherit
	// the previous target's warm window merely because the pointer kept moving.
	tt.Advance(tooltipDelay / 2)
	if tt.HasText("First tip") || tt.HasText("Second tip") {
		t.Fatalf("a new hover target inherited the previous delay: %q", tt.Texts())
	}
	tt.Advance(tooltipDelay / 2)
	if !tt.HasText("Second tip") {
		t.Fatal("the new hover target did not show its tip after its own delay")
	}
}

func TestTooltipFollowsRapidHoverBetweenButtons(t *testing.T) {
	tt := NewTester(func() {
		Column().Children(func() {
			Row().Style(style.Width(360), style.Height(40), style.Gap(8)).Children(func() {
				Button("First").Label("First").Tooltip("First tip").OnClick(func() {})
				Button("Second").Label("Second").Tooltip("Second tip").OnClick(func() {})
			})
			Box().Style(style.Width(360), style.Height(160))
		})
	}, 500, 260)
	t.Cleanup(tt.Close)
	tt.Frame()
	if err := tt.Hover("First"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if !tt.HasText("First tip") {
		t.Fatal("the first button did not show its tip")
	}
	// Move directly to another button, without first resting on empty space.
	if err := tt.Hover("Second"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if tt.HasText("First tip") || !tt.HasText("Second tip") {
		t.Fatalf("rapid hover kept the wrong tip: %q", tt.Texts())
	}
}

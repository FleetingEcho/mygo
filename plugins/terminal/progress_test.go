package terminal

import (
	"fmt"
	"strings"
	"testing"
)

func TestProgress(t *testing.T) {
	loadLib(t)
	term, err := New(Options{Conn: newPipe()})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	term.Feed([]byte("\x1b]9;a notification\a"))
	if got, ok := term.Progress(); ok {
		t.Fatalf("progress without a report: %+v", got)
	}
	for _, c := range []struct {
		body string
		want Progress
	}{
		{"4;1;42", Progress{ProgressNormal, 42, true}},
		{"4;1;-1", Progress{State: ProgressNormal}},
		{"4;2", Progress{State: ProgressError}},
		{"4;3", Progress{State: ProgressIndeterminate}},
		{"4;3;", Progress{State: ProgressIndeterminate}},
		{"4;4", Progress{State: ProgressPaused}},
		{"4;0;0", Progress{}},
		{"4;0;", Progress{}},
	} {
		for _, end := range []string{"\a", "\x1b\\"} {
			term.Feed([]byte("\x1b]9;" + c.body + end))
			if got, ok := term.Progress(); !ok || got != c.want {
				t.Errorf("%q: %+v, %v, want %+v", c.body, got, ok, c.want)
			}
		}
	}
}

func TestScreenRowTextWhileScrolledBack(t *testing.T) {
	loadLib(t)
	term, err := New(Options{Conn: newPipe()})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	for i := range 100 {
		term.Feed(fmt.Appendf(nil, "line %d\r\n", i))
	}
	_, rows := term.Size()
	term.ScrollToRow(0)
	if got := strings.TrimRight(term.RowText(0), " "); got != "line 0" {
		t.Fatalf("shown first: %q", got)
	}
	if got := strings.TrimRight(term.ScreenRowText(rows-2), " "); got != "line 99" {
		t.Fatalf("last of the screen: %q", got)
	}
	if term.Viewport().AtBottom {
		t.Error("reading the screen scrolled the terminal")
	}
}

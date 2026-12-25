//go:build windows && (amd64 || arm64)

package spellcheck

import (
	"errors"
	"slices"
	"sync"
	"testing"
)

func newEnglish(t *testing.T) *Checker {
	c, err := New()
	if errors.Is(err, errors.ErrUnsupported) {
		t.Skip("Windows has no spelling checker here: ", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	if !slices.Contains(c.Languages(), "en-US") {
		t.Skipf("no en-US dictionary, only %q", c.Languages())
	}
	return c
}

// The system's checker finds words behind emoji and combining marks. Nothing
// here is learned: that would write the user's dictionary.
func TestWindowsChecks(t *testing.T) {
	c := newEnglish(t)
	english := []string{"en-US"}
	text := "👩‍🚀 The the cafe\u0301 is realy 𝒳 nice, don’t recieve it. 你好 дмо"
	check := func() (out []string) {
		t.Helper()
		ranges, err := c.Check(t.Context(), text, english)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range ranges {
			out = append(out, string([]rune(text)[r.Start:r.End]))
		}
		return out
	}
	if got := check(); !slices.Equal(got, []string{"realy", "recieve"}) {
		t.Errorf("misspelled: %q", got)
	}
	got, err := c.Suggest(t.Context(), "recieve", english)
	if err != nil || len(got) == 0 || got[0] != "receive" {
		t.Errorf("suggested %q, %v", got, err)
	}
	if err := c.Ignore("realy"); err != nil {
		t.Fatal(err)
	}
	if got := check(); !slices.Equal(got, []string{"recieve"}) {
		t.Errorf("misspelled after ignoring: %q", got)
	}
	if got, err := c.Check(t.Context(), "", nil); err != nil || got != nil {
		t.Errorf("an empty text: %v, %v", got, err)
	}
	if _, err := c.Check(t.Context(), "a\x00recieve", english); err != nil {
		t.Errorf("a text with a NUL: %v", err)
	}
}

func TestWindowsFromManyGoroutines(t *testing.T) {
	c := newEnglish(t)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 10 {
				if got, err := c.Check(t.Context(), "a wrnog word", []string{"en-US"}); err != nil || !slices.Equal(got, []Range{{2, 7}}) {
					t.Errorf("found %v, %v", got, err)
				}
			}
		})
	}
	wg.Wait()
	c.Close()
	if _, err := c.Check(t.Context(), "a wrnog word", []string{"en-US"}); !errors.Is(err, ErrClosed) {
		t.Errorf("after closing: %v", err)
	}
}

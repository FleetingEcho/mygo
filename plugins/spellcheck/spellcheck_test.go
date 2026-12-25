package spellcheck

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"
)

// fakeSystem has the words of each language.
type fakeSystem struct {
	words   map[string][]string
	user    []string
	learned []string
	closed  int
}

func (f *fakeSystem) languages() (all, user []string, err error) {
	return slices.Sorted(maps.Keys(f.words)), f.user, nil
}

func (f *fakeSystem) check(_ context.Context, text []rune, language string) (out []Range, err error) {
	for _, w := range words(text) {
		if !slices.Contains(f.words[language], string(text[w.Start:w.End])) {
			out = append(out, w)
		}
	}
	return out, nil
}

func (f *fakeSystem) suggest(_ context.Context, word, language string) ([]string, error) {
	return f.words[language], nil
}

func (f *fakeSystem) learn(word, language string) error {
	f.learned = append(f.learned, language+":"+word)
	return nil
}

func (f *fakeSystem) close() { f.closed++ }

func TestLanguagesTogether(t *testing.T) {
	f := &fakeSystem{words: map[string][]string{
		"en-US": {"house", "the"}, "de-DE": {"Haus", "das"}, "ru": {"дом"},
	}}
	c := &Checker{sys: f, all: []string{"de-DE", "en-US", "ru"}, user: []string{"en-US", "de-DE"}, ignored: map[string]bool{}}
	text := "the Haus дом дмо xyz 家 Σ"
	found := func(languages ...string) (out []string) {
		t.Helper()
		ranges, err := c.Check(t.Context(), text, languages)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range ranges {
			out = append(out, string([]rune(text)[r.Start:r.End]))
		}
		return out
	}
	for _, c := range []struct{ languages, want []string }{
		{nil, []string{"xyz"}},
		{[]string{"en-US"}, []string{"Haus", "xyz"}},
		{[]string{"en-GB", "ru-RU"}, []string{"Haus", "дмо", "xyz"}},
		{[]string{"fr"}, nil},
	} {
		if got := found(c.languages...); !slices.Equal(got, c.want) {
			t.Errorf("in %q: %q, want %q", c.languages, got, c.want)
		}
	}
	if got, _ := c.Suggest(t.Context(), "the", nil); !slices.Equal(got, []string{"house", "Haus", "das"}) {
		t.Errorf("suggested %q", got)
	}
	c.Learn("дмо")
	c.Learn("xyz")
	found("de-DE")
	c.Learn("xyz")
	if !slices.Equal(f.learned, []string{"ru:дмо", "en-US:xyz", "de-DE:xyz"}) {
		t.Errorf("learned %q", f.learned)
	}
	c.Ignore("xyz")
	if got := found("en-US"); !slices.Equal(got, []string{"Haus"}) {
		t.Errorf("after ignoring: %q", got)
	}
	if err := c.Learn("家"); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("learning a word of no dictionary: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := c.Check(ctx, text, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: %v", err)
	}
	c.Close()
	c.Close()
	if f.closed != 1 {
		t.Errorf("closed %d times", f.closed)
	}
}

func TestMatch(t *testing.T) {
	all := []string{"de_DE", "en_GB", "en_US", "sr-Cyrl-RS", "sr-Latn-RS"}
	for _, c := range [][2][]string{
		{{"en-US"}, {"en_US"}},
		{{"en_US.UTF-8", "C", ""}, {"en_US"}},
		{{"en-AU", "en-GB", "de-AT"}, {"en_GB", "de_DE"}},
		{{"sr-Latn"}, {"sr-Latn-RS"}},
		{{"sr"}, {"sr-Cyrl-RS"}},
		{{"zh-Hans-CN"}, nil},
	} {
		if got := match(c[0], all); !slices.Equal(got, c[1]) {
			t.Errorf("match(%q) = %q, want %q", c[0], got, c[1])
		}
	}
}

func TestWords(t *testing.T) {
	text := []rune("👩‍🚀 don’t 'quoted' cafe\u0301s a-b x2 '")
	var got []string
	for _, w := range words(text) {
		got = append(got, string(text[w.Start:w.End]))
	}
	if want := []string{"don’t", "quoted", "cafe\u0301s", "a", "b", "x"}; !slices.Equal(got, want) {
		t.Errorf("the words are %q, want %q", got, want)
	}
}

func TestUTF16Offsets(t *testing.T) {
	text := []rune("a👩‍🚀 e\u0301x")
	at := utf16Map(text)
	// a, a pair, a joiner, a pair, a space, e, its accent, x.
	if r, ok := runeRange(at, 7, 3); !ok || string(text[r.Start:r.End]) != "e\u0301x" {
		t.Errorf("the word is %v %v", r, ok)
	}
	for _, bad := range [][2]int{{-1, 1}, {0, 0}, {9, 2}, {10, 1}, {50, 1}} {
		if r, ok := runeRange(at, bad[0], bad[1]); ok {
			t.Errorf("%v is %v", bad, r)
		}
	}
}

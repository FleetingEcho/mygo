package mdeditor

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// linkEditor is an editor whose links the pointer goes to.
type linkEditor struct {
	t   *testing.T
	tt  *ui.Tester
	doc *Document
	v   *View
}

func newLinkEditor(t *testing.T, source string, opts Options, size ...float32) *linkEditor {
	w, h := float32(900), float32(600)
	if len(size) == 2 {
		w, h = size[0], size[1]
	}
	e := &linkEditor{t: t, doc: NewDocument(source), v: new(View)}
	e.tt = ui.NewTester(func() { *e.v = Editor(e.doc, opts) }, w, h)
	t.Cleanup(e.tt.Close)
	e.tt.Frame()
	e.tt.Frame()
	return e
}

// rects are the lines of the text s in the window.
func (e *linkEditor) rects(s string) []ui.Rect {
	e.t.Helper()
	text := e.doc.Text().String()
	i := strings.Index(text, s)
	if i < 0 {
		e.t.Fatalf("no %q in %q", s, text)
	}
	start := len([]rune(text[:i]))
	rects, ok := e.doc.RangeRects(start, start+len([]rune(s)))
	if !ok {
		e.t.Fatalf("%q does not show", s)
	}
	b := e.v.Text().Bounds()
	for i := range rects {
		rects[i].X += b.X
		rects[i].Y += b.Y
	}
	return rects
}

func middle(r ui.Rect) ui.Point { return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2} }

func (e *linkEditor) rest(p ui.Point) {
	e.tt.MoveTo(p)
	e.tt.Advance(linkCardDelay)
	e.tt.Frame()
}

func (e *linkEditor) card() (ui.Rect, bool) { return e.tt.Find("Link preview") }

func (e *linkEditor) wantCard(shown bool, when string) {
	e.t.Helper()
	e.tt.Frame()
	if _, ok := e.card(); ok != shown {
		e.t.Fatalf("%s: the card shows is %v, want %v: %q", when, ok, shown, e.tt.Texts())
	}
}

func TestLinkCardShowsTheRealAddress(t *testing.T) {
	const link = "https://accounts.google.com@evil.example:8080/login?next=1"
	e := newLinkEditor(t, "Go to [https://google.com]("+link+") now.", Options{})
	at := middle(e.rects("google")[0])
	e.tt.MoveTo(at)
	e.tt.Advance(linkCardDelay / 2)
	e.wantCard(false, "before the delay")
	e.tt.Advance(linkCardDelay)
	e.wantCard(true, "after it")
	for _, s := range []string{"evil.example:8080", link, "Open", "Copy link", "Edit link", "Remove link"} {
		if !e.tt.HasExactText(s) {
			t.Errorf("the card has no %q: %q", s, e.tt.Texts())
		}
	}
	for _, name := range []string{"Open", "Copy link", "Edit link", "Remove link"} {
		if _, ok := e.tt.AccessByRole(ui.RoleButton, name); !ok {
			t.Errorf("no button named %q", name)
		}
	}
	if opened := e.tt.OpenedURLs(); len(opened) > 0 {
		t.Errorf("showing the card opened %q", opened)
	}
}

func TestLinkHostIsNotDisguised(t *testing.T) {
	for link, want := range map[string]string{
		"https://example.com/a":            "example.com",
		"HTTP://Example.COM":               "example.com",
		"https://google.com@evil.example/": "evil.example",
		"https://bücher.example/":          "xn--bcher-kva.example",
		"https://аррӏе.com/":               "xn--80ak6aa92e.com", // Cyrillic
		"https://例え。テスト/":                  "xn--r8jz45g.xn--zckzah",
		"https://[::1]:80/":                "[::1]:80",
		"mailto:a@b.c":                     "",
		"notes/a.md":                       "",
		"https://bad host/":                "",
	} {
		if got := linkHost(link); got != want {
			t.Errorf("linkHost(%q) = %q, want %q", link, got, want)
		}
	}
	if got, want := shownAddress("https://a.b/\u202egnp.exe\u200b\n"), "https://a.b/%E2%80%AEgnp.exe%E2%80%8B%0A"; got != want {
		t.Errorf("shownAddress = %q, want %q", got, want)
	}
	if got := shownAddress(strings.Repeat("x", linkCardRunes+5)); len([]rune(got)) != linkCardRunes+1 {
		t.Errorf("a long address shows %d runes", len([]rune(got)))
	}
}

func TestLinkCardStaysForThePointerAndGoesWithIt(t *testing.T) {
	e := newLinkEditor(t, "See [the site](https://a.example/) and more words after it here.", Options{})
	link := middle(e.rects("the site")[0])
	e.rest(link)
	card, ok := e.card()
	if !ok {
		t.Fatal("no card")
	}
	e.tt.MoveTo(ui.Point{X: card.X + 20, Y: card.Y - 1})
	e.tt.Advance(linkCardLinger / 2)
	e.tt.MoveTo(middle(card))
	e.tt.Advance(4 * linkCardLinger)
	e.wantCard(true, "with the pointer in the card")
	e.tt.MoveTo(link)
	e.tt.Advance(4 * linkCardLinger)
	e.wantCard(true, "back on the link")
	e.tt.MoveTo(middle(e.rects("words")[0]))
	e.tt.Advance(linkCardLinger / 2)
	e.wantCard(true, "just left")
	e.tt.Advance(linkCardLinger)
	e.wantCard(false, "away from it")
	if n := e.v.state.linkCard.cancel; n != nil {
		t.Error("a timer is left")
	}
	// Passing over opens nothing.
	e.tt.MoveTo(link)
	e.tt.Advance(linkCardDelay / 2)
	e.tt.MoveTo(middle(e.rects("words")[0]))
	e.tt.Advance(2 * linkCardDelay)
	e.wantCard(false, "after passing over")
}

func TestLinkCardCloses(t *testing.T) {
	long := strings.Repeat("\n\nA paragraph.", 80)
	for name, act := range map[string]func(e *linkEditor){
		"typing":     func(e *linkEditor) { e.tt.Type("x") },
		"Escape":     func(e *linkEditor) { e.tt.Key(0, ui.KeyEscape) },
		"dialog":     func(e *linkEditor) { e.v.state.jumpOpen.Set(true); e.tt.Frame() },
		"link field": func(e *linkEditor) { e.v.state.linkOpen.Set(true); e.tt.Frame() },
		"scroll":     func(e *linkEditor) { e.tt.Scroll(middle(e.rects("the site")[0]), 0, 60); e.tt.Frame() },
		"press":      func(e *linkEditor) { e.tt.Press(middle(e.rects("words")[0]), 0) },
		"a caret":    func(e *linkEditor) { e.tt.Key(0, ui.KeyRight) },
	} {
		t.Run(name, func(t *testing.T) {
			e := newLinkEditor(t, "See [the site](https://a.example/) and more words."+long, Options{})
			e.tt.ClickAt(middle(e.rects("more")[0]))
			e.rest(middle(e.rects("the site")[0]))
			e.wantCard(true, "at first")
			if !e.v.Text().Focused() {
				t.Fatal("the card took the focus")
			}
			act(e)
			e.wantCard(false, "after "+name)
			if name != "Escape" {
				return
			}
			// It opens no more until the pointer has left the link.
			at := middle(e.rects("the site")[0])
			e.rest(ui.Point{X: at.X + 2, Y: at.Y})
			e.wantCard(false, "still on the link")
			e.tt.MoveTo(middle(e.rects("words")[0]))
			e.rest(at)
			e.wantCard(true, "back on it")
		})
	}
}

// Escape reaches a card whose editor has not the keyboard.
func TestLinkCardEscapeWithoutFocus(t *testing.T) {
	e := newLinkEditor(t, "See [the site](https://a.example/).", Options{})
	e.rest(middle(e.rects("the site")[0]))
	e.wantCard(true, "at first")
	e.tt.Key(0, ui.KeyEscape)
	e.wantCard(false, "after Escape")
}

func TestLinkCardOfSeveralLinks(t *testing.T) {
	long := "with quite a long text that has to go over to the next line of the paragraph"
	e := newLinkEditor(t, "[one](https://one.example/) and [two](https://two.example/), "+strings.Repeat("words ", 6)+"["+long+"](https://long.example/)", Options{}, 520, 500)
	e.rest(middle(e.rects("one")[0]))
	if !e.tt.HasExactText("one.example") {
		t.Fatalf("not the first link: %q", e.tt.Texts())
	}
	e.rest(middle(e.rects("two")[0]))
	if !e.tt.HasExactText("two.example") || e.tt.HasExactText("one.example") {
		t.Fatalf("not the second link: %q", e.tt.Texts())
	}
	lines := e.rects(long)
	if len(lines) < 2 {
		t.Fatalf("the link is on %d line", len(lines))
	}
	for i, line := range []ui.Rect{lines[0], lines[len(lines)-1]} {
		e.tt.MoveTo(ui.Point{X: 5, Y: 495})
		e.tt.Advance(4 * linkCardLinger)
		e.wantCard(false, "away")
		e.rest(middle(line))
		card, ok := e.card()
		if !ok || !e.tt.HasExactText("long.example") {
			t.Fatalf("no card on line %d", i)
		}
		if card.Y < line.Y+line.H || card.Y > line.Y+line.H+12 {
			t.Errorf("the card of line %d is at %v, the line at %v", i, card, line)
		}
	}
}

func TestLinkCardButtons(t *testing.T) {
	const source = "See [**the** site](https://a.example/) here."
	open := func(opts Options) *linkEditor {
		e := newLinkEditor(t, source, opts)
		e.tt.ClickAt(middle(e.rects("here")[0]))
		e.rest(middle(e.rects("site")[0]))
		return e
	}
	click := func(e *linkEditor, name string) {
		t.Helper()
		if err := e.tt.Click(name); err != nil {
			t.Fatal(err)
		}
		e.wantCard(false, "after "+name)
	}
	e := open(Options{})
	click(e, "Open")
	if got := e.tt.OpenedURLs(); !slices.Equal(got, []string{"https://a.example/"}) {
		t.Errorf("opened %q", got)
	}
	e = open(Options{})
	click(e, "Copy link")
	if got := e.tt.Clipboard(); got != "https://a.example/" {
		t.Errorf("copied %q", got)
	}
	e = open(Options{})
	anchor, caret := e.doc.Selection()
	click(e, "Remove link")
	if got := strings.TrimSpace(e.doc.Markdown()); got != "See **the** site here." {
		t.Errorf("removing left %q", got)
	}
	if a, c := e.doc.Selection(); a != anchor || c != caret || !e.v.Text().Focused() {
		t.Error("removing moved the caret or took the focus")
	}
	e.doc.Undo()
	if got := strings.TrimSpace(e.doc.Markdown()); got != strings.TrimSpace(NewDocument(source).Markdown()) {
		t.Errorf("one undo left %q", got)
	}
	for _, preset := range []Preset{Simple, Notion} {
		e = open(Options{Preset: preset})
		click(e, "Edit link")
		if !e.v.state.linkOpen.Peek() || e.v.state.linkURL.Peek() != "https://a.example/" {
			t.Fatal("Edit does not open the field with the address")
		}
		e.v.state.linkURL.Set("https://b.example/")
		e.tt.Key(0, ui.KeyEnter)
		if got := e.doc.Markdown(); strings.Contains(got, "a.example") || strings.Count(got, "b.example") != 1 {
			t.Errorf("preset %d: not the whole link was edited: %q", preset, got)
		}
	}
}

func TestLinkCardOfAnchorsPagesAndFootnotes(t *testing.T) {
	var pages, files []string
	opts := Options{OpenWikiLink: func(s string) { pages = append(pages, s) }, OpenLocalLink: func(s string) { files = append(files, s) }}
	e := newLinkEditor(t, "[down](#the-end) [lost](#nowhere) [[Other note|other]] [[#The end|there]] [file](docs/a.md) note[^1]\n\n## The end\n\nWhat the section says.\n\n[^1]: Said by someone.", opts)
	show := func(s string, want ...string) {
		t.Helper()
		e.tt.MoveTo(ui.Point{X: 5, Y: 590})
		e.tt.Advance(4 * linkCardLinger)
		e.rest(middle(e.rects(s)[0]))
		e.wantCard(true, s)
		for _, w := range want {
			if !e.tt.HasText(w) {
				t.Errorf("%s: the card has no %q: %q", s, w, e.tt.Texts())
			}
		}
	}
	show("down", "The end", "What the section says.", "#the-end", "Open")
	show("lost", "#nowhere", "No heading has this address")
	if e.tt.HasExactText("Open") {
		t.Error("a link to nowhere opens")
	}
	show("there", "The end", "What the section says.", "[[#The end]]", "Open")
	show("other", "[[Other note]]", "Open")
	if err := e.tt.Click("Open"); err != nil || !slices.Equal(pages, []string{"Other note"}) {
		t.Errorf("opened the pages %q, %v", pages, err)
	}
	show("other")
	if err := e.tt.Click("Copy link"); err != nil || e.tt.Clipboard() != "[[Other note]]" {
		t.Errorf("copied %q, %v", e.tt.Clipboard(), err)
	}
	show("file", "docs/a.md")
	if err := e.tt.Click("Open"); err != nil || !slices.Equal(files, []string{"docs/a.md"}) {
		t.Errorf("opened the files %q, %v", files, err)
	}
	show(string(richtext.ObjectReplacement), "Said by someone.", "Go to footnote")
}

func TestLinkCardReadOnlyAndOff(t *testing.T) {
	const source = "See [the site](https://a.example/)."
	e := newLinkEditor(t, source, Options{ReadOnly: true, Preset: Notion})
	e.rest(middle(e.rects("site")[0]))
	e.wantCard(true, "read-only")
	if e.tt.HasExactText("Edit link") || e.tt.HasExactText("Remove link") || !e.tt.HasExactText("Copy link") {
		t.Errorf("the buttons of a read-only card: %q", e.tt.Texts())
	}
	e = newLinkEditor(t, source, Options{NoLinkPreview: true})
	e.rest(middle(e.rects("site")[0]))
	e.wantCard(false, "turned off")
}

// The formats over a selection and the lists under the caret have the place.
func TestLinkCardLeavesRoomForOtherMenus(t *testing.T) {
	e := newLinkEditor(t, "See [the site](https://a.example/) and more.", Options{Preset: Notion})
	e.tt.ClickAt(middle(e.rects("more")[0]))
	e.doc.SetSelection(0, 3)
	e.tt.Frame()
	e.rest(middle(e.rects("site")[0]))
	e.wantCard(false, "with a selection")
	e.doc.SetSelection(e.doc.Text().Len(), e.doc.Text().Len())
	e.tt.Type(" /")
	if !e.v.state.slashOpen {
		t.Fatal("the slash menu is not open")
	}
	e.tt.MoveTo(middle(e.rects("more")[0]))
	e.rest(middle(e.rects("site")[0]))
	e.wantCard(false, "with the slash menu open")
}

// TestLinkCardImage writes what a card looks like when MDEDITOR_SHOTS is set.
func TestLinkCardImage(t *testing.T) {
	s := newStandsEditor(t, "See [the site](https://xn--80ak6aa92e.example/a/very/long/path/that/does/not/fit/on/one/line/of/the/card?with=a&query=too) now.", Options{})
	e := &linkEditor{t: t, tt: s.tt, doc: s.doc, v: &s.view}
	e.rest(middle(e.rects("site")[0]))
	e.wantCard(true, "for the picture")
	e.tt.Advance(linkCardDelay)
	s.shot("linkcard")
}

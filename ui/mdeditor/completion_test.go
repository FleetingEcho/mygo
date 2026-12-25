package mdeditor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

func testCompleters() []Completer {
	among := func(names ...string) func(string) []Completion {
		return func(query string) (found []Completion) {
			for _, n := range names {
				if strings.Contains(strings.ToLower(n), strings.ToLower(query)) {
					found = append(found, Completion{Title: n, Link: richtext.WikiLink(n)})
				}
			}
			return found
		}
	}
	people := among("Ada", "张三")
	return []Completer{
		{Triggers: []string{"[[", "【【"}, Label: "Notes", Find: among("Note One", "计划")},
		{Triggers: []string{"@"}, Label: "People", Find: func(q string) []Completion {
			found := people(q)
			for i := range found {
				found[i].Text, found[i].Link = "@"+found[i].Title+" ", ""
			}
			return found
		}},
	}
}

func TestCompletions(t *testing.T) {
	for _, c := range []struct {
		source, typed string
		keys          []ui.Key
		more, want    string
	}{
		{"", "see [[note o", []ui.Key{ui.KeyEnter}, " x", "see [[Note One]] x"},
		{"", "【【计", []ui.Key{ui.KeyTab}, "", "[[计划]]"},
		{"", "[[", []ui.Key{ui.KeyDown, ui.KeyEnter}, "", "[[计划]]"},
		{"", "你好@", []ui.Key{ui.KeyDown, ui.KeyEnter}, "x", "你好@张三 x"},
		{"", "a@", []ui.Key{ui.KeyEnter}, "b", "a@\n\nb"},
		{"", "@ad", []ui.Key{ui.KeyEscape, ui.KeyEnter}, "b", "@ad\n\nb"},
		{"", "@zz", []ui.Key{ui.KeyEnter}, "b", "@zz\n\nb"},
		{"`code` x\n", " @a", []ui.Key{ui.KeyEnter}, "", "`code` x @Ada"},
	} {
		d := NewDocument(c.source)
		tt, _ := emojiTester(d, Options{Completers: testCompleters()})
		d.SetSelection(d.Text().Len(), d.Text().Len())
		typeEach(tt, c.typed)
		for _, k := range c.keys {
			tt.Key(0, k)
		}
		typeEach(tt, c.more)
		if got := strings.TrimSpace(d.Markdown()); got != c.want {
			t.Errorf("%q: %q, want %q", c.typed, got, c.want)
		}
	}
}

func TestCompletionIsOneUndoStep(t *testing.T) {
	d := NewDocument("")
	tt, _ := emojiTester(d, Options{Completers: testCompleters()})
	typeEach(tt, "@ad")
	if !tt.HasText("Ada") {
		t.Fatal("no list")
	}
	if err := tt.Click("Ada"); err != nil {
		t.Fatal(err)
	}
	if got := d.Text().String(); got != "@Ada " {
		t.Fatalf("chosen %q", got)
	}
	d.Undo()
	if got := d.Text().String(); got != "@ad" {
		t.Errorf("undone %q", got)
	}
}

func TestNoCompletionsInCodeOrReadOnly(t *testing.T) {
	d := NewDocument("```\nx\n```\n")
	tt, _ := emojiTester(d, Options{Completers: testCompleters()})
	d.SetSelection(0, 0)
	typeEach(tt, "@")
	if tt.HasText("Ada") {
		t.Error("a list in code")
	}
}

func TestWikiLinkOpens(t *testing.T) {
	d := NewDocument("[[Note#Part|it]]\n")
	opened := ""
	ui.NewTester(func() {
		state := newState(d, Options{OpenWikiLink: func(name string) { opened = name }})
		openClicked(d, state, d.Text().AttributesAt(0).Link)
	}, 100, 100).Frame()
	if opened != "Note#Part" {
		t.Errorf("opened %q", opened)
	}
}

func TestSlashInChinese(t *testing.T) {
	items := append(DefaultSlashItems(), SlashItem{Title: "今天的日期", Keywords: "rq riqi", Action: func(d *Document) { d.InsertText("2026") }})
	items[1].Title, items[1].Keywords = "一级标题", "bt1 biaoti1 h1"
	for typed, want := range map[string]string{"、biaoti1": "# x", "／标题": "# x", "/rq": "2026x", "a、bt1": "a、bt1\n\nx"} {
		d := NewDocument("")
		tt, _ := emojiTester(d, Options{Slash: items})
		typeEach(tt, typed)
		tt.Key(0, ui.KeyEnter)
		typeEach(tt, "x")
		if got := strings.TrimSpace(d.Markdown()); got != want {
			t.Errorf("%q: %q, want %q", typed, got, want)
		}
	}
}

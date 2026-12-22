package main

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestFileRoundTrip(t *testing.T) {
	for _, src := range []string{"", "\ufeff# 标题\r\n\r\n* 一\r\n", "a\n\nb", "a\r\nb\n"} {
		f, err := readFile(strings.NewReader(src))
		if err != nil {
			t.Fatal(err)
		}
		var out strings.Builder
		if err := writeFile(&out, f); err != nil || out.String() != src {
			t.Fatalf("write %q: %q, %v", src, out.String(), err)
		}
	}
	if _, err := readFile(strings.NewReader("\xff")); err == nil {
		t.Fatal("invalid UTF-8 accepted")
	}
	var out strings.Builder
	broken := file{err: errors.New("sync failed"), bom: true}
	if err := writeFile(&out, broken); err != broken.err || out.Len() != 0 {
		t.Fatal("wrote a failed snapshot")
	}
}

func TestVisualEditAndUndo(t *testing.T) {
	const src = "\ufeff* 例子\r\n\r\nBody\r\n"
	saved, err := readFile(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	current := saved
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			editor(saved, func(f file) { current = f }, func(bool) {})
		})
	}, 1000, 720)
	tt.Frame()
	if err := tt.Click("Markdown document"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyEnd)
	tt.Type("2")
	var out strings.Builder
	if err := writeFile(&out, current); err != nil || out.String() != strings.Replace(src, "Body", "Body2", 1) || equal(saved, current) {
		t.Fatalf("edited: %q %v", out.String(), err)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if !equal(saved, current) {
		t.Errorf("undo: %q", current.text.String())
	}
}

func TestBothPanesEditOneFile(t *testing.T) {
	current, err := readFile(strings.NewReader("Body\n"))
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			editor(current, func(f file) { current = f }, func(bool) {})
		})
	}, 900, 600)
	tt.Frame()
	for _, label := range []string{"Split editor", "Raw Markdown", "Markdown document"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		if label == "Split editor" {
			continue
		}
		if label == "Raw Markdown" {
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Type("Raw")
			if got := current.text.String(); got != "Raw" {
				t.Fatalf("raw edit: %q", got)
			}
		} else {
			tt.Key(ui.Cmd, ui.KeyEnd)
			tt.Type("2")
		}
	}
	if got := current.text.String(); got != "Raw2" {
		t.Fatalf("after editing both panes: %q, %v", got, current.err)
	}
}

func TestWelcome(t *testing.T) {
	for _, tc := range []struct{ locale, title string }{{"en", "A night under the stars"}, {"zh-Hans", "星空观测手记"}} {
		t.Run(tc.locale, func(t *testing.T) {
			var start launch
			f := start.untitled(tc.locale)
			if !strings.Contains(f.text.String(), tc.title) || start.untitled(tc.locale).text.Len() != 0 {
				t.Fatal("unexpected initial or new document")
			}
			tt := ui.NewTester(func() {
				ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					editor(f, func(file) { t.Error("opening the notebook marked it edited") }, func(bool) {})
				})
			}, 1000, 720)
			tt.Frame()
			if _, ok := tt.Find("Markdown document"); !ok {
				t.Fatalf("not in visual mode: %q", tt.Texts())
			}
		})
	}
	var restored launch
	restored.opened.Store(true)
	if restored.untitled("en").text.Len() != 0 {
		t.Fatal("example after restore")
	}
}

// Every video and sound the welcome shows is one it carries.
func TestWelcomeMedia(t *testing.T) {
	dir, err := writeWelcomeMedia()
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	link := regexp.MustCompile(`\]\((media/[^)]+)\)`)
	for _, text := range []string{welcome, welcomeZH} {
		links := link.FindAllStringSubmatch(text, -1)
		if len(links) < 2 {
			t.Fatalf("media: %q", links)
		}
		for _, m := range links {
			if _, err := os.Stat(filepath.Join(dir, m[1])); err != nil {
				t.Fatal(err)
			}
		}
	}
}

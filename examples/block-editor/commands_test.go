package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui/mdeditor"
)

func TestChineseBlocksKeepTheirKinds(t *testing.T) {
	want := mdeditor.DefaultSlashItems()
	got := chineseBlocks()
	if len(got) != len(want) {
		t.Fatalf("%d blocks, want %d", len(got), len(want))
	}
	for i := range got {
		if got[i].Kind != want[i].Kind || got[i].Level != want[i].Level || got[i].Title == "" || got[i].Keywords == "" {
			t.Errorf("block %d: %+v", i, got[i])
		}
	}
}

func TestNotesAreFound(t *testing.T) {
	base := t.TempDir()
	for _, f := range []string{"计划.md", "sub/Other Plan.md", "sub/a.md", "a.md", "x.txt", ".git/b.md"} {
		p := filepath.Join(base, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	n := &noteIndex{base: base, files: listNotes(base)}
	if len(n.files) != 4 {
		t.Fatalf("files %q", n.files)
	}
	links := func(query string) (links []string) {
		for _, c := range n.find(query) {
			links = append(links, c.Link)
		}
		slices.Sort(links)
		return links
	}
	if got := links("计"); !slices.Equal(got, []string{"wiki:计划"}) {
		t.Errorf("计: %q", got)
	}
	// Two notes of one name are told apart by their folders.
	if got := links("a"); !slices.Contains(got, "wiki:sub/a") || !slices.Contains(got, "wiki:a") {
		t.Errorf("a: %q", got)
	}
	for name, want := range map[string]string{"other plan": "sub/Other Plan.md", "sub/a": "sub/a.md", "a#Part": "a.md", "计划.md": "计划.md", "none": "", "../a": ""} {
		got, ok := n.path(name)
		if ok != (want != "") || ok && got != filepath.Join(base, filepath.FromSlash(want)) {
			t.Errorf("path(%q) = %q, %v", name, got, ok)
		}
	}
}

func TestMentions(t *testing.T) {
	people := mentioned("@张三 and a@b.com, 问@Li_4 and @张三")
	if !slices.Equal(people, []string{"张三", "Li_4"}) {
		t.Fatalf("people %q", people)
	}
	now := time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)
	if got := mentions(people, "mt", now, true); len(got) != 1 || got[0].Text != "2027-01-01" {
		t.Errorf("mt: %+v", got)
	}
	if got := mentions(people, "li", now, false); len(got) != 1 || got[0].Text != "@Li_4 " {
		t.Errorf("li: %+v", got)
	}
}

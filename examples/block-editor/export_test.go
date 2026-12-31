package main

import (
	"bytes"
	"compress/zlib"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// With MYGO_E2E the tests run in an app, whose windows stay hidden, and
// TestPrintPDF prints with the system's web view.
func TestMain(m *testing.M) {
	// What tests keep is not the user's.
	dir, err := os.MkdirTemp("", "block-editor-test-")
	if err != nil {
		panic(err)
	}
	mygo.App.SetPath(mygo.PathUserData, dir)
	exit := func(code int) {
		os.RemoveAll(dir)
		os.Exit(code)
	}
	if os.Getenv("MYGO_E2E") == "" {
		exit(m.Run())
	}
	code := 1
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.WhenReady(func() {
		go func() {
			code = m.Run()
			mygo.App.Quit()
		}()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		exit(1)
	}
	exit(code)
}

func TestPrintPDF(t *testing.T) {
	if os.Getenv("MYGO_E2E") == "" {
		t.Skip("set MYGO_E2E=1 to print with the system's web view")
	}
	if !printsPDF() {
		t.Skip(errNoPDF)
	}
	content := file{text: ui.NewTextBuffer("# Heading 标题\n\nQuietly printed text.\n\n```go\nreturn 1\n```\n\n![big](big.png)\n\n![remote](https://example.org/x.png)").Snapshot(), folder: t.TempDir()}
	// Past the two megabytes WebView2 takes of a page as a string.
	big := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 3<<20)...)
	if err := os.WriteFile(filepath.Join(content.folder, "big.png"), big, 0o600); err != nil {
		t.Fatal(err)
	}
	page := exportPage(content, "Note", true)
	windows := len(mygo.Windows())
	pdf, err := mygo.HTMLToPDF(t.Context(), page, pdfOptions(mygo.PageA4))
	if err != nil {
		t.Fatal(err)
	}
	if path := os.Getenv("MYGO_PDF"); path != "" {
		if err := os.WriteFile(path, pdf, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) || !regexp.MustCompile(`/MediaBox\s*\[\s*0\s+0\s+59[45]`).Match(pdf) {
		t.Errorf("no A4 PDF: %.200q", pdf)
	}
	if runtime.GOOS == "windows" {
		// Every character of the text has a glyph the PDF maps back to it.
		characters := pdfCharacters(pdf)
		for _, r := range "Heading标题Quietlyprintedtext.return1remote" {
			if !characters[r] {
				t.Errorf("the PDF does not have %q", r)
			}
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := mygo.HTMLToPDF(ctx, page, pdfOptions(mygo.PageA4)); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: %v", err)
	}
	if n := len(mygo.Windows()); n != windows {
		t.Errorf("%d windows left", n-windows)
	}
}

// pdfCharacters returns the characters the ToUnicode maps of a PDF hold.
func pdfCharacters(pdf []byte) map[rune]bool {
	found := map[rune]bool{}
	for _, stream := range regexp.MustCompile(`(?s)stream\r?\n(.*?)endstream`).FindAllSubmatch(pdf, -1) {
		r, err := zlib.NewReader(bytes.NewReader(stream[1]))
		if err != nil {
			continue
		}
		text, _ := io.ReadAll(r)
		if !bytes.Contains(text, []byte("beginbfchar")) && !bytes.Contains(text, []byte("beginbfrange")) {
			continue
		}
		number := func(s string) rune {
			n, _ := strconv.ParseUint(s, 16, 32)
			return rune(n)
		}
		for _, m := range regexp.MustCompile(`(?m)^<(\w+)> <(\w+)>$`).FindAllStringSubmatch(string(text), -1) {
			found[number(m[2])] = true
		}
		for _, m := range regexp.MustCompile(`(?m)^<(\w+)> <(\w+)> <(\w+)>$`).FindAllStringSubmatch(string(text), -1) {
			for i := range number(m[2]) - number(m[1]) + 1 {
				found[number(m[3])+i] = true
			}
		}
	}
	return found
}

func TestExportPage(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "notes")
	if err := os.Mkdir(base, 0o700); err != nil {
		t.Fatal(err)
	}
	png := []byte("\x89PNG\r\n\x1a\npicture")
	for _, path := range []string{filepath.Join(dir, "out.png"), filepath.Join(base, "in side.png")} {
		if err := os.WriteFile(path, png, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(base, "assets", "deep.png"), png)
	source := "![[deep.png]] ![](in%20side.png) ![out](../out.png) ![abs](" + filepath.ToSlash(filepath.Join(dir, "out.png")) + ") ![[in side.png]] ![none](none.png)"
	page := exportPage(file{text: ui.NewTextBuffer(source).Snapshot(), folder: base}, "Note", false)
	if n := strings.Count(page, "data:image/png;base64,"); n != 3 {
		t.Errorf("%d pictures in the page, want those within the folder: %s", n, page)
	}
	if !strings.Contains(page, "<title>Note</title>") || !strings.Contains(page, `src="none.png"`) {
		t.Errorf("page: %s", page)
	}
}

func TestFileMenuHasExport(t *testing.T) {
	for locale, label := range map[string]string{"en": "Export", "zh-Hans": "导出"} {
		items := fileMenu(locale)
		i := slices.IndexFunc(items, func(it *mygo.MenuItem) bool { return it.Label == label })
		if i < 1 || len(items[i].Submenu) != 2 {
			t.Fatalf("%s: no %s in %d items", locale, label, len(items))
		}
		standard := mygo.NewMenu([]*mygo.MenuItem{{Role: mygo.RoleFileMenu}}).Items()[0].Submenu
		if len(items) != len(standard)+2 {
			t.Errorf("%s: the File menu has %d items besides Export, want %d", locale, len(items)-2, len(standard))
		}
	}
}

func TestPaperSize(t *testing.T) {
	for locale, want := range map[string]mygo.PageSize{"en-US": mygo.PageLetter, "es-MX": mygo.PageLetter, "en-GB": mygo.PageA4, "zh-CN": mygo.PageA4, "en": mygo.PageA4, "": mygo.PageA4} {
		if got := paperSize(locale); got != want {
			t.Errorf("%q: %v", locale, got)
		}
	}
}

func TestTextOrder(t *testing.T) {
	names := []string{"张", "李", "b", "A", "王"}
	slices.SortFunc(names, textOrder("zh-Hans"))
	if got := strings.Join(names, ""); got != "Ab李王张" {
		t.Errorf("order %q", got)
	}
}

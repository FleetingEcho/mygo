package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
)

// userData gives the test its own data of the app.
func userData(t *testing.T) string {
	t.Helper()
	was, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, was) })
	return dir
}

func names(t *testing.T, dir string) string {
	t.Helper()
	files, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var all []string
	for _, f := range files {
		all = append(all, f.Name())
	}
	return strings.Join(all, " ")
}

func TestSafeNames(t *testing.T) {
	for name, want := range map[string]string{
		"a.png": "a.png", "截图 2026.png": "截图 2026.png", `..\..\x.png`: "x.png", "../../x.png": "x.png", "..": "file", "": "file",
		"a:b?.png": "a_b_.png", "con.png": "_con.png", "COM1": "_COM1", "console.png": "console.png", "end. ": "end", "a\x00b": "a_b",
	} {
		if got := safeName(name); got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
	if got := safeName(strings.Repeat("长", 200) + ".png"); len(got) > 200 || !strings.HasSuffix(got, "长.png") {
		t.Errorf("long: %d bytes, %q", len(got), got)
	}
}

func TestAddressesReadBack(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a b.png", "a(1).png", "50%.png", "%20.png", "c#d.png", "图片.png", "a&b=c+d;e,f'g!.png", "[x].png", "sub/目录 1/a.png"} {
		file := filepath.Join(dir, filepath.FromSlash(name))
		for _, folder := range []string{dir, filepath.Join(dir, "elsewhere")} {
			address := addressOf(folder, file)
			doc := mdeditor.NewDocument(mdeditor.NewDocument("![x](" + address + ")").Markdown())
			got := references(doc)
			if len(got) != 1 {
				t.Fatalf("%q: references %q", name, got)
			}
			back, ok := localPath(got[0])
			if !filepath.IsAbs(back) {
				back = filepath.Join(folder, back)
			}
			if !ok || back != file {
				t.Errorf("%q written %q reads %q", file, address, back)
			}
		}
	}
	if got := address("a:b.png"); got != "./a:b.png" {
		t.Errorf("colon: %q", got)
	}
	if runtime.GOOS == "windows" {
		if got, _ := localPath("C:/a%20b.png"); filepath.VolumeName(got) != "C:" {
			t.Errorf("a drive: %q", got)
		}
	}
}

func TestStore(t *testing.T) {
	dir, out := t.TempDir(), t.TempDir()
	h := newHome(filepath.Join(dir, "x.md"), "")
	store := func(f mdeditor.ImageFile, folder string) (string, error) { return h.store(t.Context(), f, folder) }
	add := func(f mdeditor.ImageFile, folder, want string) {
		t.Helper()
		if got, err := store(f, folder); err != nil || got != want {
			t.Errorf("%s into %q: %q, %v, want %q", f.Name, folder, got, err, want)
		}
	}
	one := mdeditor.ImageFile{Name: "a.png", Data: []byte("one")}
	two := mdeditor.ImageFile{Name: "a.png", Data: []byte("two")}
	longer := mdeditor.ImageFile{Name: "a.png", Data: []byte("three")}
	add(one, "assets", "assets/a.png")
	add(two, "assets", "assets/a-2.png")
	add(one, "assets", "assets/a.png")
	add(two, "assets", "assets/a-2.png")
	add(longer, "assets", "assets/a-3.png")
	add(mdeditor.ImageFile{Name: "../../b.png", Data: []byte("b")}, "assets", "assets/b.png")
	add(one, filepath.Join(dir, "new", "deep"), "new/deep/a.png")
	if got := names(t, filepath.Join(dir, "assets")); got != "a-2.png a-3.png a.png b.png" {
		t.Errorf("assets: %s", got)
	}
	file := write(t, filepath.Join(out, "报告 1.pdf"), []byte("pdf"))
	dropped := mdeditor.ImageFile{Name: "报告 1.pdf", Path: file}
	add(dropped, "assets", "assets/"+address("报告 1.pdf"))
	add(dropped, "", addressOf(dir, file))
	inside := write(t, filepath.Join(dir, "sub", "in.txt"), nil)
	add(mdeditor.ImageFile{Name: "in.txt", Path: inside}, "", "sub/in.txt")
	add(mdeditor.ImageFile{Name: "in.txt", Path: inside}, "sub", "sub/in.txt")

	// What cannot be taken, and why.
	for name, f := range map[string]mdeditor.ImageFile{
		"gone": {Name: "gone.png", Path: filepath.Join(out, "gone.png")}, "folder": {Name: filepath.Base(out), Path: out}} {
		for _, folder := range []string{"", "assets"} {
			_, err := store(f, folder)
			if _, ofFile := errors.AsType[*mdeditor.FileError](err); !ofFile || !strings.Contains(err.Error(), f.Name) {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
	// A folder that is a file.
	_, err := store(one, "sub/in.txt")
	if _, ofFile := errors.AsType[*mdeditor.FileError](err); err == nil || ofFile {
		t.Errorf("a folder that cannot be: %v", err)
	}
}

type failingReader struct{ err error }

func (f failingReader) Read([]byte) (int, error) { return 0, f.err }

// A copy that fails or is stopped leaves nothing behind.
func TestPartialCopiesGo(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	full := errors.New("disk full")
	src := source{10, func() (io.ReadCloser, error) {
		return io.NopCloser(io.MultiReader(strings.NewReader("some"), failingReader{full})), nil
	}}
	if _, err := putFile(t.Context(), root, ".", "a.png", src); !errors.Is(err, full) {
		t.Errorf("failed: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := putFile(ctx, root, ".", "a.png", sourceOf([]byte("x"))); !errors.Is(err, context.Canceled) {
		t.Errorf("stopped: %v", err)
	}
	if got := names(t, dir); got != "" {
		t.Errorf("left %s", got)
	}
}

func fileOf(text, folder string) file {
	return file{text: ui.NewTextBuffer(text).Snapshot(), folder: folder}
}

func save(t *testing.T, f file, path string) string {
	t.Helper()
	if err := mygo.WriteFileSafely(path, func(w io.Writer) error { return writeFile(w, f) }); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// Saving takes the files a document names along, and changes its text only
// where another file has a name already.
func TestSavingTakesFilesAlong(t *testing.T) {
	draft, dir := filepath.Join(userData(t), "Attachments", "x"), t.TempDir()
	write(t, filepath.Join(draft, "assets", "a.png"), []byte("a"))
	write(t, filepath.Join(draft, "assets", "b c.png"), []byte("b"))
	write(t, filepath.Join(draft, "assets", "unused.png"), []byte("u"))
	const text = "* ![a](assets/a.png)\n\n[b](assets/b%20c.png) and [web](https://example.com) and ![gone](assets/none.png)\n\n![[a.png|30]]\n"
	target := filepath.Join(dir, "doc.md")
	if got := save(t, fileOf(text, draft), target); got != text {
		t.Errorf("the text changed: %s", got)
	}
	if got := names(t, filepath.Join(dir, "assets")); got != "a.png b c.png" {
		t.Errorf("assets: %s", got)
	}
	// Again, nothing more is copied; in a folder that has others by the
	// name, they are left.
	save(t, fileOf(text, draft), target)
	if got := names(t, filepath.Join(dir, "assets")); got != "a.png b c.png" {
		t.Errorf("saved again: %s", got)
	}
	other := t.TempDir()
	write(t, filepath.Join(other, "assets", "a.png"), []byte("another"))
	write(t, filepath.Join(dir, "note.md"), nil)
	got := save(t, fileOf(text+"\n[note](note.md#part)\n", dir), filepath.Join(other, "doc.md"))
	if !strings.Contains(got, "* ![a](assets/a-2.png)") || !strings.Contains(got, "(assets/b%20c.png)") || !strings.Contains(got, "![[assets/a-2.png|30]]") ||
		!strings.Contains(got, "note.md#part)") || strings.Contains(got, "(note.md") {
		t.Errorf("renamed: %s", got)
	}
	if data, _ := os.ReadFile(filepath.Join(other, "assets", "a.png")); string(data) != "another" {
		t.Error("another file was overwritten")
	}
	if _, err := os.Stat(filepath.Join(other, "note.md")); err == nil {
		t.Error("a note was copied")
	}
}

// What a recovery copy tells of the folder is not part of the text.
func TestRecoveryKnowsTheFolder(t *testing.T) {
	data := userData(t)
	folder := filepath.Join(data, "Attachments", "图 --> x")
	copyOf := filepath.Join(data, "Recovery", "Markdown-md", "session", "id")
	if err := os.MkdirAll(filepath.Dir(copyOf), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"", "![a](assets/a.png)", "a\r\nb\r\n"} {
		f, err := readFile(strings.NewReader(text))
		if err != nil {
			t.Fatal(err)
		}
		f.folder = folder
		if got := save(t, f, copyOf); got == text {
			t.Error("the copy does not name the folder")
		}
		in, err := os.Open(copyOf)
		if err != nil {
			t.Fatal(err)
		}
		back, err := readFile(in)
		in.Close()
		if err != nil || back.folder != folder || !equal(back, f) {
			t.Errorf("%q came back %q in %q, %v", text, back.text.String(), back.folder, err)
		}
	}
}

func TestSweepKeepsWhatIsNamed(t *testing.T) {
	data := userData(t)
	for _, d := range []string{"OLD", "NAMED", "NEW"} {
		write(t, filepath.Join(data, "Attachments", d, "assets", "a.png"), nil)
	}
	write(t, filepath.Join(data, "Recovery", "Markdown-md", "s", "id"), []byte("x\n<!--files:C%3A%5CNAMED-->"))
	now := time.Now()
	for _, d := range []string{"OLD", "NAMED"} {
		at := now.Add(-2 * draftAge)
		if err := os.Chtimes(filepath.Join(data, "Attachments", d), at, at); err != nil {
			t.Fatal(err)
		}
	}
	sweepDrafts(now)
	if got := names(t, filepath.Join(data, "Attachments")); got != "NAMED NEW" {
		t.Errorf("kept %s", got)
	}
}

// A picture pasted in a document not saved yet shows, is saved with it, and
// is found from its new folder.
func TestPasteThenSave(t *testing.T) {
	userData(t)
	h := newHome("", "")
	f := fileOf("Text", h.at())
	f.home = h
	current := f
	tt := editorTester(t, f, func(f file) { current = f })
	defer tt.Close()
	paste := func(data []byte) {
		t.Helper()
		if err := tt.Focus("Markdown document"); err != nil {
			t.Fatal(err)
		}
		tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, data))))
		before := h.doc.Version()
		tt.Key(ui.Cmd, ui.KeyV)
		wait.Until(t, "the picture", func() bool { tt.Frame(); return h.doc.Version() != before })
	}
	paste(pngOf(30, 20))
	was := h.at()
	if current.folder != was || len(names(t, filepath.Join(was, "assets"))) == 0 {
		t.Fatalf("in %q: %q", current.folder, current.text.String())
	}
	url := references(h.doc)[0]
	if !strings.HasPrefix(url, "assets/") {
		t.Fatalf("named %q", url)
	}
	// Another file has that name where the document is saved.
	dir := t.TempDir()
	write(t, filepath.Join(dir, filepath.FromSlash(url)), []byte("another"))
	path := filepath.Join(dir, "x.md")
	saved := save(t, current, path)
	done := false
	h.follow(path, func(fn func()) { posted <- fn }, func(rewritten bool, err error) {
		done = true
		if !rewritten || err != nil {
			t.Errorf("rewritten %v, %v", rewritten, err)
		}
	})
	for !done {
		wait.For(t, "the files", posted)()
	}
	tt.Frame()
	if got := current.text.String(); got != saved || current.folder != dir || h.base() != dir {
		t.Errorf("the editor has %q in %q, the file %q", got, current.folder, saved)
	}
	if got := references(h.doc)[0]; got == url {
		t.Error("it names the other file")
	} else if _, err := h.load(got); err != nil {
		t.Error(err)
	}
	paste(pngOf(31, 20))
	if got := strings.Fields(names(t, filepath.Join(dir, "assets"))); len(got) != 3 {
		t.Errorf("the next picture is not beside the document: %q", got)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(url))); string(data) != "another" {
		t.Error("another file was overwritten")
	}
}

var posted = make(chan func(), 16)

func TestSettingsAreKept(t *testing.T) {
	userData(t)
	if s := readSettings(); !s.CopyDropped || s.AddWithoutAsking || !s.PasteWithoutAsking {
		t.Errorf("at first %+v", s)
	}
	want := mdeditor.ImageSettings{Folder: "pics", AddWithoutAsking: true}
	if err := writeSettings(want); err != nil {
		t.Fatal(err)
	}
	if got := readSettings(); got != want {
		t.Errorf("read %+v", got)
	}
}

func TestPlaces(t *testing.T) {
	data := userData(t)
	at := func(n int) mdeditor.Position { return mdeditor.Position{Top: mdeditor.TextPlace{Paragraph: n}} }
	for i := range maxPlaces + 20 {
		if err := keepPlace(filepath.Join(data, fmt.Sprint(i)), at(i)); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(readPlaces()); n != maxPlaces {
		t.Errorf("%d kept", n)
	}
	if _, ok := placeIn(filepath.Join(data, "3")); ok {
		t.Error("the oldest is kept")
	}
	if got, ok := placeIn(filepath.Join(data, "100")); !ok || got != at(100) {
		t.Errorf("%+v, %v", got, ok)
	}
	write(t, filepath.Join(data, "positions.json"), []byte("{broken"))
	if _, ok := placeIn(filepath.Join(data, "100")); ok {
		t.Error("read a broken list")
	}
	if err := keepPlace(filepath.Join(data, "1"), at(1)); err != nil {
		t.Fatal(err)
	}
}

// Closed and opened again, in a window of another size, a document is where it
// was.
func TestReopening(t *testing.T) {
	userData(t)
	var b bytes.Buffer
	for i := range 100 {
		fmt.Fprintf(&b, "Paragraph %d %s\n\n", i, strings.Repeat("with words ", 25))
	}
	path := write(t, filepath.Join(t.TempDir(), "x.md"), b.Bytes())
	open := func() (*home, *ui.Tester) {
		f := fileOf(b.String(), "")
		h := newHome(path, "")
		f.home = h
		return h, editorTester(t, f, func(file) { t.Error("opening marked the document edited") })
	}
	h, tt := open()
	h.doc.ScrollToParagraph(50, 0)
	h.doc.SetSelection(9000, 9000)
	h.doc.ScrollToParagraph(50, 0)
	tt.Frame()
	tt.Frame()
	want, ok := h.view.Position()
	if err := h.keepPlace(); err != nil || !ok || want.Top.Paragraph < 40 {
		t.Fatalf("%+v, %v", want, err)
	}
	tt.Close()
	h, tt = open()
	defer tt.Close()
	tt.Resize(700, 500)
	for range 3 {
		tt.Frame()
	}
	if got, ok := h.view.Position(); !ok || got.Top != want.Top || got.Caret != want.Caret {
		t.Errorf("at %+v, want %+v", got, want)
	}
}

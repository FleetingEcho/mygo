package mdeditor

import (
	"context"
	"errors"
	"fmt"
	"image"
	"net/url"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// filesEditor is an editor whose stores name each file by its folder.
type filesEditor struct {
	*standsEditor
	folders []string // what each file was stored in
	errs    []error
	gate    chan struct{} // what the stores wait for, when set
	stopped chan error    // what stopped a store that waited
	fail    func(name string) error
}

func newFilesEditor(t *testing.T, source string, change func(*Options)) *filesEditor {
	t.Helper()
	e := &filesEditor{stopped: make(chan error, 8)}
	hold := func(ctx context.Context) error {
		if e.gate == nil {
			return nil
		}
		select {
		case <-e.gate:
			return nil
		case <-ctx.Done():
			e.stopped <- ctx.Err()
			return ctx.Err()
		}
	}
	name := func(folder, file string) string { return path.Join(filepath.ToSlash(folder), file) }
	opts := Options{Preset: Notion, SourceMode: true,
		OnError: func(err error) { e.errs = append(e.errs, err) },
		Media:   func(string) (*ui.VideoPlayer, error) { return testPlayer(t), nil },
		ImageStore: func(ctx context.Context, files []ImageFile, folder string) (images []Image, failed error) {
			if err := hold(ctx); err != nil {
				return nil, err
			}
			for _, f := range files {
				if e.fail != nil {
					if err := e.fail(f.Name); err != nil {
						images, failed = append(images, Image{}), err
						continue
					}
				}
				e.folders = append(e.folders, folder)
				images = append(images, Image{Name: f.Name, URL: name(folder, f.Name)})
			}
			return images, failed
		},
		FileStore: func(ctx context.Context, paths []string, folder string) (files []File, err error) {
			if err := hold(ctx); err != nil {
				return nil, err
			}
			for _, p := range paths {
				e.folders = append(e.folders, folder)
				files = append(files, File{Name: filepath.Base(p), URL: name(folder, filepath.Base(p))})
			}
			return files, nil
		},
	}
	if change != nil {
		change(&opts)
	}
	e.standsEditor = newStandsEditor(t, source, opts)
	e.doc.SetImageSettings(ImageSettings{CopyDropped: true, AddWithoutAsking: true})
	return e
}

// done waits until nothing is being added.
func (e *filesEditor) done() {
	e.t.Helper()
	wait.Until(e.t, "the files", func() bool {
		e.tt.Frame()
		d := &e.view.state.imageDrop
		return !e.view.state.imageLoading && len(d.waiting) == 0
	})
	e.frame()
}

// at returns the point fraction of the way down the paragraph holding word.
func (e *filesEditor) at(word string, fraction float32) ui.Point {
	e.t.Helper()
	p := e.paragraph(word)
	text := e.view.Text().Bounds()
	for _, b := range e.doc.VisibleParagraphs() {
		if b.Index == p {
			return ui.Point{X: text.X + 40, Y: text.Y + b.Top + b.Height*fraction}
		}
	}
	e.t.Fatalf("%q is out of view", word)
	return ui.Point{}
}

func (e *filesEditor) drop(at ui.Point, files ...string) {
	e.tt.DragFiles(at)
	e.tt.Frame()
	e.tt.DropFiles(at, files...)
}

func (e *filesEditor) want(markdown string) {
	e.t.Helper()
	got := strings.TrimSpace(e.doc.Markdown())
	if got != markdown {
		e.t.Errorf("the document is\n%s\nwant\n%s", got, markdown)
	}
	if again := strings.TrimSpace(NewDocument(got).Markdown()); again != got {
		e.t.Errorf("read again it is\n%s\nnot\n%s", again, got)
	}
}

func TestDropGoesBetweenBlocks(t *testing.T) {
	const source = "One\n\nTwo\n\n- a\n- b\n\n| x | y |\n| --- | --- |\n| 1 | 2 |\n\n> quoted\n\nEnd"
	for _, tc := range []struct {
		word     string
		fraction float32
		before   string // what the files go before, "" for the end
		item     bool
	}{
		{"One", 0.1, "One", false},
		{"One", 0.9, "Two", false},
		{"Two", 0.2, "Two", false},
		{"b", 0.1, "- b", true},
		{"x", 0.1, "| x", false},
		{"1", 0.9, "> quoted", false},
		{"End", 0.9, "", false},
	} {
		t.Run(tc.word+fmt.Sprint(tc.fraction), func(t *testing.T) {
			e := newFilesEditor(t, source, nil)
			e.doc.SetSelection(1, 1)
			e.drop(e.at(tc.word, tc.fraction), "/x/b.png", "/x/a.pdf", "/x/clip.mp4")
			e.done()
			files := []string{"![b.png](assets/b.png)", "[a.pdf](assets/a.pdf)", "![clip.mp4](assets/clip.mp4)"}
			var want string
			switch {
			case tc.item:
				want = strings.Replace(source, tc.before, "- "+strings.Join(files, "\n- ")+"\n"+tc.before, 1)
			case tc.before == "":
				want = source + "\n\n" + strings.Join(files, "\n\n")
			default:
				want = strings.Replace(source, tc.before, strings.Join(files, "\n\n")+"\n\n"+tc.before, 1)
			}
			e.want(want)
			e.doc.Undo()
			if got := strings.TrimSpace(e.doc.Markdown()); got != source {
				t.Errorf("one undo left\n%s", got)
			}
		})
	}
}

// A quotation is a block, which files go beside; put within one they are
// quoted.
func TestDropAtAQuotation(t *testing.T) {
	e := newFilesEditor(t, "> one\n>\n> two\n\nEnd", nil)
	e.drop(e.at("two", 0.1), "/x/b.png")
	e.done()
	e.want("> one\n\n> two\n\n![b.png](assets/b.png)\n\nEnd")
	at := placement{text: e.doc.Text()}
	at.before(1)
	insertFiles(e.doc, at, []Image{{Name: "c.png", URL: "c.png"}})
	e.want("> one\n\n> ![c.png](c.png)\n\n> two\n\n![b.png](assets/b.png)\n\nEnd")
}

// Files let go between an item and what is nested under it go under it, and
// leave the rest there.
func TestDropWithinAnItem(t *testing.T) {
	const source = "- a\n\n    under\n    - b\n- c"
	e := newFilesEditor(t, source, nil)
	e.drop(e.at("under", 0.1), "/x/b.png")
	e.done()
	text := e.doc.Text()
	if n := text.ParagraphStyleAt(text.ParagraphStart(1)).Indent; n != 1 || text.ParagraphCount() != 5 {
		t.Errorf("the file is at level %d of %d paragraphs", n, text.ParagraphCount())
	}
	again := NewDocument(e.doc.Markdown()).Text()
	if got, want := outlineOf(again), outlineOf(text); got != want {
		t.Errorf("read again it is\n%s\nnot\n%s", got, want)
	}
	e.doc.Undo()
	if got, want := outlineOf(e.doc.Text()), outlineOf(NewDocument(source).Text()); got != want {
		t.Errorf("one undo left\n%s", got)
	}
}

func TestDropKeepsFrontMatterFirst(t *testing.T) {
	e := newFilesEditor(t, "---\ntitle: x\n---\n\nBody", nil)
	e.drop(e.at("title", 0), "/x/b.png")
	e.done()
	e.want("---\ntitle: x\n---\n\n![b.png](assets/b.png)\n\nBody")
}

// The line shows where the files would go, follows the pointer, and goes as
// they leave.
func TestDropLine(t *testing.T) {
	e := newFilesEditor(t, "One\n\nTwo\n\nThree", nil)
	text := e.view.Text().Bounds()
	gap := func(word string) (int, int) {
		p := e.at(word, 0)
		return int(text.X + text.W/2), int(p.Y - 1)
	}
	lit := func(word string) bool {
		x, y := gap(word)
		c := e.tt.Image().RGBAAt(x, y)
		return int(c.B) > int(c.R)+80
	}
	e.tt.DragFiles(e.at("Two", 0.1))
	e.frame()
	if !lit("Two") || lit("Three") {
		t.Fatal("no line above the second block")
	}
	e.tt.DragFiles(e.at("Two", 0.9))
	e.frame()
	if lit("Two") || !lit("Three") {
		t.Fatal("the line did not follow")
	}
	e.tt.DragFilesOut()
	e.frame()
	if lit("Three") {
		t.Fatal("the line stays")
	}
	// Dropped without a place, files go to the caret.
	e.doc.SetSelection(3, 3)
	dropFiles(e.view.state, []string{"/x/b.png"}, e.view.state.opts)
	e.done()
	if got := e.doc.Markdown(); !strings.HasPrefix(got, "One\n\n![b.png]") {
		t.Errorf("without a place: %q", got)
	}
}

// fileList is what the file manager copies of files called names.
func fileList(t *testing.T, names ...string) transfer.Data {
	t.Helper()
	dir := filepath.ToSlash(t.TempDir())
	var urls []string
	for _, n := range names {
		u := url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(dir, "/") + "/" + n}
		urls = append(urls, u.String())
	}
	return transfer.New(transfer.NewItem(transfer.Bytes(transfer.FileList, []byte(strings.Join(urls, "\n"))),
		transfer.Bytes(transfer.Text, []byte(strings.Join(names, "\n")))))
}

func TestPasteGoesToTheCaret(t *testing.T) {
	for _, tc := range []struct {
		name, source, at, want string
		selected               int // runes selected from at
	}{
		{"paragraph", "One two\n\nEnd", " two", "One\n\nIMG\n\nPDF\n\ntwo\n\nEnd", 0},
		{"start", "One\n\nEnd", "One", "IMG\n\nPDF\n\nOne\n\nEnd", 0},
		{"selection", "One two three\n\nEnd", "two", "One\n\nIMG\n\nPDF\n\nthree\n\nEnd", 4},
		{"heading", "# Title\n\nEnd", "tle", "# Title\n\nIMG\n\nPDF\n\nEnd", 0},
		{"code", "```go\na\nb\n```\n\nEnd", "a", "```go\na\nb\n```\n\nIMG\n\nPDF\n\nEnd", 0},
		{"code selected", "```go\na\nb\n```\n\nEnd", "a", "```go\na\nb\n```\n\nIMG\n\nPDF\n\nEnd", 1},
		{"item", "1. one\n2. two\n\nEnd", "\ntwo", "1. one IMG\n2. PDF\n3. two\n\nEnd", 0},
		{"nested item", "- one\n  - in\n- two", "\ntwo", "- one\n    - in IMG\n    - PDF\n- two", 0},
		{"task", "- [x] one\n- [ ] two", "\ntwo", "- [x] one IMG\n- [ ] PDF\n- [ ] two", 0},
		{"quotation", "> one\n\nEnd", "\nEnd", "> one\n\n> IMG\n\n> PDF\n\nEnd", 0},
		{"end of a paragraph", "One\n\nEnd", "\nEnd", "One\n\nIMG\n\nPDF\n\nEnd", 0},
		{"end", "One", "", "One\n\nIMG\n\nPDF", 0},
		{"cell", "| x | y |\n| --- | --- |\n| 1 | 2 |", "1", "| x | y |\n| --- | --- |\n| IMG PDF 1 | 2 |", 0},
		{"cells selected", "| x | y |\n| --- | --- |\n| 1 | 2 |", "1", "| x | y |\n| --- | --- |\n| 1 | 2 IMG PDF |", 3},
		{"across blocks", "One\n\nTwo\n\nEnd", "ne", "O\n\nIMG\n\nPDF\n\nwo\n\nEnd", 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newFilesEditor(t, tc.source, nil)
			text := e.doc.Text().String()
			at := len([]rune(text[:strings.Index(text, tc.at)]))
			if tc.at == "" {
				at = len([]rune(text))
			}
			e.doc.SetSelection(at, at+tc.selected)
			data := fileList(t, "b.png", "a.pdf")
			e.tt.SetClipboardData(data)
			if err := e.tt.Focus(DefaultMessages().Document); err != nil {
				t.Fatal(err)
			}
			e.doc.SetSelection(at, at+tc.selected)
			e.tt.Key(ui.Cmd, ui.KeyV)
			e.done()
			want := strings.NewReplacer("IMG", "![b.png](assets/b.png)", "PDF", "[a.pdf](assets/a.pdf)").Replace(tc.want)
			got := strings.TrimSpace(e.doc.Markdown())
			if got != want {
				t.Errorf("got\n%s\nwant\n%s", got, want)
			}
			if again := strings.TrimSpace(NewDocument(got).Markdown()); again != got {
				t.Errorf("read again it is\n%s", again)
			}
			e.doc.Undo()
			if got := e.doc.Text().String(); got != text {
				t.Errorf("undo left %q", got)
			}
		})
	}
}

// With blocks selected whole a paste goes after them, and replaces nothing.
func TestPasteAfterSelectedBlocks(t *testing.T) {
	e := newFilesEditor(t, "One\n\nTwo\n\nEnd", nil)
	if err := e.tt.Focus(DefaultMessages().Document); err != nil {
		t.Fatal(err)
	}
	e.doc.SetSelection(1, 1)
	e.tt.Key(0, ui.KeyEscape)
	e.tt.Key(ui.Shift, ui.KeyDown)
	data := fileList(t, "b.png")
	e.tt.SetClipboardData(data)
	e.tt.Key(ui.Cmd, ui.KeyV)
	e.done()
	e.want("One\n\nTwo\n\n![b.png](assets/b.png)\n\nEnd")
}

// A picture alone is pasted as one, and text beside it wins.
func TestPastePicture(t *testing.T) {
	picture := transfer.Bytes(transfer.PNG, []byte("PNG"))
	e := newFilesEditor(t, "One", nil)
	if err := e.tt.Focus(DefaultMessages().Document); err != nil {
		t.Fatal(err)
	}
	e.tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.Text, []byte(" text")), picture)))
	e.tt.Key(ui.Cmd, ui.KeyV)
	e.done()
	e.want("One text")
	e.doc.SetImageSettings(ImageSettings{NameByContent: true, PasteWithoutAsking: true})
	e.tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.HTML, []byte(`<img src="https://example.com/a.png">`)), picture)))
	e.tt.Key(ui.Cmd, ui.KeyV)
	e.done()
	name := contentName([]byte("PNG"))
	e.want("One text\n\n![" + name + "](assets/" + name + ")")
	if len(e.errs) != 0 {
		t.Error(e.errs)
	}
}

// A Markdown file dropped is opened, and the files with it added; one copied
// and pasted is linked.
func TestMarkdownFiles(t *testing.T) {
	var opened []string
	e := newFilesEditor(t, "One", func(o *Options) { o.OpenMarkdown = func(p string) { opened = append(opened, path.Base(p)) } })
	e.drop(e.at("One", 0.9), "/x/a.md", "/x/b.png", "/x/c.md")
	e.done()
	if !slices.Equal(opened, []string{"a.md", "c.md"}) {
		t.Errorf("opened %q", opened)
	}
	e.want("One\n\n![b.png](assets/b.png)")
	e.doc.Undo()
	if err := e.tt.Focus(DefaultMessages().Document); err != nil {
		t.Fatal(err)
	}
	data := fileList(t, "note.md")
	e.tt.SetClipboardData(data)
	e.doc.SetSelection(3, 3)
	e.tt.Key(ui.Cmd, ui.KeyV)
	e.done()
	e.want("One\n\n[note.md](assets/note.md)")
	if len(opened) != 2 {
		t.Errorf("a paste opened %q", opened[2:])
	}
}

// What is typed, moved and deleted while files are copied does not misplace
// them, and drops made meanwhile wait their turn.
func TestFilesFollowEditsAndQueue(t *testing.T) {
	e := newFilesEditor(t, "One\n\nTwo\n\nThree", nil)
	e.gate = make(chan struct{})
	e.drop(e.at("Three", 0.1), "/x/first.png")
	e.frame()
	e.drop(e.at("Two", 0.1), "/x/second.png")
	e.frame()
	insert := func(at int, s string) {
		e.doc.Edit(func(ed *richtext.Edit) { ed.ReplaceString(at, at, s, richtext.Attributes{}) })
		e.frame()
	}
	insert(0, "Zero\n")
	insert(e.doc.Text().Len(), "?")
	e.doc.SetSelection(2, 2)
	close(e.gate)
	e.done()
	e.want("Zero\n\nOne\n\n![second.png](assets/second.png)\n\nTwo\n\n![first.png](assets/first.png)\n\nThree?")
	if a, c := e.doc.Selection(); a != 2 || c != 2 {
		t.Errorf("the caret the user moved went to %d, %d", a, c)
	}
	if len(e.errs) != 0 {
		t.Error(e.errs)
	}
}

func TestStoppingFiles(t *testing.T) {
	e := newFilesEditor(t, "One", nil)
	e.gate = make(chan struct{})
	e.drop(e.at("One", 0.9), "/x/first.png")
	e.tt.Advance(2 * slowFiles)
	e.press(DefaultMessages().Cancel)
	if err := wait.For(t, "the store", e.stopped); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	e.done()
	if _, ok := e.tt.Find(DefaultMessages().AddingFiles); ok {
		t.Error("the note stays")
	}
	e.want("One")
	// Closing the window stops it too.
	e.drop(e.at("One", 0.9), "/x/first.png")
	e.frame()
	e.tt.Close()
	if err := wait.For(t, "the store", e.stopped); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if len(e.errs) != 0 {
		t.Errorf("stopping reported %v", e.errs)
	}
}

// What a store could not take is said, and the rest is added.
func TestSomeFilesFail(t *testing.T) {
	e := newFilesEditor(t, "One", nil)
	e.fail = func(name string) error {
		if name == "gone.png" {
			return &FileError{errors.New("gone.png is gone")}
		}
		return nil
	}
	e.drop(e.at("One", 0.9), "/x/gone.png", "/x/b.png")
	e.done()
	e.want("One\n\n![b.png](assets/b.png)")
	if len(e.errs) != 1 || e.errs[0].Error() != "gone.png is gone" {
		t.Errorf("errors %v", e.errs)
	}
	version := e.doc.Version()
	e.drop(e.at("One", 0.9), "/x/gone.png")
	e.done()
	if e.doc.Version() != version || !e.doc.images.remember {
		t.Errorf("a file that failed changed the document or the settings: %+v", e.doc.images)
	}
}

// Files from elsewhere are asked about, to copy or to link; those in the
// document's folder are not.
func TestCopyOrLink(t *testing.T) {
	base := t.TempDir()
	var saved ImageSettings
	e := newFilesEditor(t, "One", func(o *Options) {
		o.ImageBase = base
		o.OnImageSettings = func(s ImageSettings) { saved = s }
	})
	e.doc.images = imageChoice{}
	m := DefaultMessages()
	e.drop(e.at("One", 0.9), filepath.Join(base, "sub", "in.png"))
	e.done()
	if len(e.folders) != 1 || e.folders[0] != "" {
		t.Fatalf("a file of the document's folder went to %q", e.folders)
	}
	elsewhere := filepath.Join(t.TempDir(), "out.png")
	e.drop(e.at("One", 0.9), elsewhere)
	e.frame()
	if _, ok := e.tt.Find(m.CopyFilesHint); !ok {
		t.Fatalf("not asked: %q", e.tt.Texts())
	}
	e.shot("copy_or_link")
	e.press(m.Add)
	e.done()
	if want := filepath.Join(base, "assets"); len(e.folders) != 2 || e.folders[1] != want {
		t.Fatalf("copied to %q, want %q", e.folders, want)
	}
	// The usual folder is kept as such, for documents of other folders.
	if saved != (ImageSettings{CopyDropped: true, NameByContent: true, AddWithoutAsking: true}) {
		t.Errorf("saved %+v", saved)
	}
	e.doc.images = imageChoice{}
	e.drop(e.at("One", 0.9), elsewhere)
	e.frame()
	e.press(m.LinkFiles)
	if _, ok := e.tt.Find(m.CopyIntoFolder); ok {
		t.Error("a folder is asked for files that stay")
	}
	e.press(m.Add)
	e.done()
	if len(e.folders) != 3 || e.folders[2] != "" || saved.CopyDropped {
		t.Errorf("linked: %q, %+v", e.folders, saved)
	}
	// Remembered, it is not asked again; canceled, nothing is added.
	e.drop(e.at("One", 0.9), elsewhere)
	e.done()
	if len(e.folders) != 4 {
		t.Error("asked again")
	}
	e.doc.images = imageChoice{}
	e.drop(e.at("One", 0.9), elsewhere)
	e.frame()
	before := e.doc.Version()
	e.press(m.Cancel)
	e.done()
	if len(e.folders) != 4 || e.doc.Version() != before {
		t.Error("canceled files were added")
	}
}

func TestFilesRefused(t *testing.T) {
	m := DefaultMessages()
	e := newFilesEditor(t, "One", func(o *Options) { o.ReadOnly, o.OpenMarkdown = true, func(string) {} })
	e.drop(e.at("One", 0.9), "/x/b.png")
	if len(e.errs) != 1 || e.errs[0].Error() != m.ReadOnlyFiles {
		t.Errorf("read-only: %v", e.errs)
	}
	e = newFilesEditor(t, "One", nil)
	at := e.at("One", 0.9)
	openSource(t, e.tt)
	e.drop(at, "/x/b.png")
	if len(e.errs) != 1 || e.errs[0].Error() != m.FilesInSource {
		t.Errorf("source: %v", e.errs)
	}
	e.want("One")
}

// Files that come while the source shows are added on the way back.
func TestFilesWaitForTheEditor(t *testing.T) {
	e := newFilesEditor(t, "One\n\nTwo", nil)
	e.gate = make(chan struct{})
	e.drop(e.at("Two", 0.1), "/x/b.png")
	e.frame()
	openSource(t, e.tt)
	close(e.gate)
	wait.Until(t, "the files", func() bool { e.tt.Frame(); return e.view.state.imageDrop.held != nil })
	e.want("One\n\nTwo")
	e.press("Editor")
	e.done()
	e.want("One\n\n![b.png](assets/b.png)\n\nTwo")
}

// Pictures are read as they come into view, off the document, and let go of
// past the budget.
func TestPicturesAreReadInView(t *testing.T) {
	var source strings.Builder
	for i := range 40 {
		fmt.Fprintf(&source, "![p%d](p%d.png)\n\nText %d\n\n", i, i, i)
	}
	source.WriteString("![wiki](gone.png)\n\n![[w.png|60]]")
	asked := make(chan string, 1000)
	bitmap := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 300, 200)))
	changes := 0
	e := newFilesEditor(t, source.String(), func(o *Options) {
		o.OnChange = func() { changes++ }
		o.LoadImage = func(src string) (ui.ImageSource, error) {
			asked <- src
			if src == "gone.png" {
				return nil, errors.New("gone")
			}
			return bitmap, nil
		}
	})
	l := &e.view.state.loader
	l.budget = 5 * 300 * 200 * 4
	version, markdown := e.doc.Version(), e.doc.Markdown()
	settled := func() {
		t.Helper()
		wait.Until(t, "the pictures", func() bool { e.frame(); return l.reading == 0 && len(l.waiting) == 0 })
	}
	settled()
	r, ok := e.doc.AttachmentRect(0)
	if !ok || r.W != 300 || r.H != 200 {
		t.Fatalf("the first picture is %+v", r)
	}
	if n := len(asked); n == 0 || n > 25 {
		t.Fatalf("%d pictures read on opening", n)
	}
	for range 2 { // the pictures push the end further down
		e.doc.ScrollToParagraph(e.doc.Text().ParagraphCount()-1, 0)
		settled()
	}
	if l.bytes > l.budget {
		t.Errorf("%d bytes kept, over %d", l.bytes, l.budget)
	}
	if first := l.images["p0.png"]; first.source != nil || first.width != 300 {
		t.Errorf("out of view: %+v", first)
	}
	if r, ok := e.doc.AttachmentRect(e.doc.Text().Len() - 1); !ok || r.W != 60 || r.H != 40 {
		t.Errorf("a wiki picture 60 wide is %+v", r)
	}
	if l.images["gone.png"].status != imageUnreadable {
		t.Error("a missing picture is not known as such")
	}
	e.doc.ScrollToParagraph(0, 0)
	settled()
	if l.images["p0.png"].source == nil {
		t.Error("back in view, it is not read again")
	}
	if e.doc.Version() != version || e.doc.Markdown() != markdown || changes != 0 {
		t.Error("showing pictures edited the document")
	}
	// Typed, another shows at once, and in a new folder all are read again.
	e.doc.Edit(func(ed *richtext.Edit) { ed.Replace(0, 0, richtext.ParseMarkdown("![new](new.png)\n\nx\n\n")) })
	settled()
	if l.images["new.png"] == nil || l.images["new.png"].source == nil {
		t.Error("a new picture is not read")
	}
	before := len(asked)
	e.view.SetImageBase(t.TempDir())
	settled()
	if len(asked) == before {
		t.Error("not read again from another folder")
	}
}

// A picture laid out beyond the edges of the view, with no room to keep it, is
// not read over and over, but once it is in view: in the text, in a table and
// in HTML, scrolled to little by little, the caret's row kept made far away.
func TestPicturesOutOfViewAreNotReadAgain(t *testing.T) {
	var source strings.Builder
	for i := range 24 {
		switch i % 3 {
		case 0:
			fmt.Fprintf(&source, "![p](p%d.png)\n\n", i)
		case 1:
			fmt.Fprintf(&source, "| a |\n| --- |\n| ![p](p%d.png) |\n\n", i)
		case 2:
			fmt.Fprintf(&source, "<p align=\"center\">\n<img src=p%d.png>\n</p>\n\n", i)
		}
	}
	asked := make(chan string, 10000)
	bitmap := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 300, 200)))
	e := newFilesEditor(t, source.String(), func(o *Options) {
		o.LoadImage = func(src string) (ui.ImageSource, error) { asked <- src; return bitmap, nil }
	})
	l := &e.view.state.loader
	l.budget = 300 * 200 * 4 // of one picture
	settle := func(where string) {
		t.Helper()
		wait.Until(t, "the pictures "+where, func() bool { e.frame(); return l.reading == 0 && len(l.waiting) == 0 })
		e.view.state.eachPicture(e.doc.VisibleParagraphs(), func(url string) {
			if l.images[url] == nil || l.images[url].source == nil {
				t.Errorf("%s, %s is in view and not read", where, url)
			}
		})
	}
	settle("on opening")
	e.doc.SetSelection(0, 0)
	for _, dy := range []float32{40, -40} {
		for i := range 150 {
			e.tt.Scroll(ui.Point{X: 300, Y: 300}, 0, dy)
			settle(fmt.Sprintf("scrolled %d times by %v", i+1, dy))
		}
		if dy > 0 && l.images["p23.png"].source == nil {
			t.Error("the end was not scrolled to")
		}
	}
	if l.images["p0.png"].source == nil {
		t.Error("back at the start, its picture is not read")
	}
	if n := len(asked); n > 24*4 {
		t.Errorf("%d pictures read going through 24 and back", n)
	}
}

func TestPositionSurvivesSizeAndEdits(t *testing.T) {
	var b strings.Builder
	for i := range 80 {
		fmt.Fprintf(&b, "Paragraph %d %s\n\n", i, strings.Repeat("with words ", 30))
	}
	e := newStandsEditor(t, b.String(), Options{})
	e.doc.ScrollToParagraph(40, 0)
	e.caretAt("40 with")
	e.doc.ScrollToParagraph(42, 0)
	e.frame()
	p, ok := e.view.Position()
	if !ok || p.Caret.Paragraph != 40 {
		t.Fatalf("position %+v, %v", p, ok)
	}
	for _, source := range []string{b.String(), "New first\n\nAnother\n\n" + b.String()} {
		changed := false
		doc := NewDocument(source)
		var view View
		tt := ui.NewTester(func() {
			view = Editor(doc, Options{OnChange: func() { changed = true }})
			view.SetPosition(p)
		}, 600, 500)
		for range 4 {
			tt.Frame()
		}
		top, ok := doc.ScrollViewport()
		if !ok || !strings.HasPrefix(doc.Text().Slice(top.Anchor.Start, doc.Text().Len()).String(), p.Top.Text) {
			t.Errorf("not at %q", p.Top.Text)
		}
		if _, caret := doc.Selection(); !strings.HasPrefix(doc.Text().Slice(caret, doc.Text().Len()).String(), "40 with") {
			t.Error("the caret is elsewhere")
		}
		if changed {
			t.Error("going there edited the document")
		}
	}
	// A shorter document takes what it can.
	doc := NewDocument("Short")
	tt := ui.NewTester(func() { Editor(doc, Options{}).SetPosition(p) }, 600, 500)
	tt.Frame()
	if _, caret := doc.Selection(); caret > 5 {
		t.Errorf("caret at %d", caret)
	}
}

func TestRewriteReferences(t *testing.T) {
	const source = "![a](assets/a.png) and [b](b.pdf)\n\n> ![[c.png|300]]\n\n| x | y |\n| --- | --- |\n| ![d](d.png) | 2 |\n\n" +
		"<video src=\"v.mp4\" controls></video>\n\n```\n![no](code.png)\n```\n\nText with <img src=\"e.png\" width=\"20\">"
	doc := NewDocument(source)
	b, err := NewBindingWithSource(doc, ui.NewTextBuffer(source))
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	if doc.RewriteReferences(func(r Reference) string { seen = append(seen, r.URL); return r.URL }) {
		t.Error("reading changed the document")
	}
	if want := []string{"assets/a.png", "b.pdf", "wiki:c.png|300", "d.png", "v.mp4", "e.png"}; !slices.Equal(seen, want) {
		t.Errorf("references %q", seen)
	}
	doc.RewriteReferences(func(r Reference) string {
		if name, ok := richtext.WikiTarget(r.URL); ok {
			return richtext.WikiLink("new/" + name)
		}
		return "new/" + r.URL
	})
	snap, err := b.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	want := strings.NewReplacer("(assets/a", "(new/assets/a", "(b.pdf", "(new/b.pdf", "c.png", "new/c.png", "d.png", "new/d.png", "v.mp4", "new/v.mp4", "e.png\"", "new/e.png\"").Replace(source)
	want = strings.Replace(want, "\" width", "\" alt=\"\" width", 1)
	want = strings.Replace(want, "codnew/e.png", "code.png", 1)
	if got := snap.String(); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	doc.Undo()
	if got := doc.Text(); doc.CanUndo() || got.Len() == 0 {
		t.Error("not one step of undo")
	}
}

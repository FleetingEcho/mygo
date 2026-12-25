package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
	"github.com/egoist/mygo/ui/richtext"
)

// A document names its pictures and files relative to its folder. One that is
// not saved yet has a folder too, among the app's data, where what is pasted
// in it goes: saving the document takes the files it names along, into the
// folder it is saved in, under the same names, so that its text need not
// change. Saving it elsewhere later does the same.

// maxFile bounds a file copied beside a document.
const maxFile = 1 << 30

// home is where the files of a window's document are.
type home struct {
	mu     sync.Mutex
	path   string // the document's file, "" for one not saved
	folder string
	// picked are files elsewhere the user linked, which are read though they
	// are not in the folder, until the window closes.
	picked map[string]bool

	// The rest is of the UI thread: the editor shown, and how far moving with
	// the document got.
	doc      *mdeditor.Document
	view     mdeditor.View
	moved    func(folder string)
	report   func(error)
	moving   bool
	position *mdeditor.Position
}

func newHome(path, folder string) *home {
	if path != "" {
		folder = filepath.Dir(path)
	} else if folder == "" {
		folder = newDraftFolder()
	}
	return &home{path: path, folder: folder, picked: map[string]bool{}}
}

func (h *home) at() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.folder
}

// base is the folder of the saved document, "" before.
func (h *home) base() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.path == "" {
		return ""
	}
	return h.folder
}

func (h *home) pick(file string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.picked[file] = true
}

func dataPath(elem ...string) string {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return ""
	}
	return filepath.Join(append([]string{dir}, elem...)...)
}

// newDraftFolder names the folder of a document not saved yet, made as the
// first file goes in.
func newDraftFolder() string {
	if root := dataPath("Attachments"); root != "" {
		return filepath.Join(root, rand.Text()[:12])
	}
	return ""
}

// draftAge is how old the folder of a document never saved gets.
const draftAge = 30 * 24 * time.Hour

// sweepDrafts deletes the folders of documents never saved which are older than
// draftAge and that no recovery copy names. Closing a document deletes nothing:
// its text may be on the clipboard, or in another document.
func sweepDrafts(now time.Time) {
	root := dataPath("Attachments")
	folders, err := os.ReadDir(root)
	if err != nil {
		return
	}
	var named []byte
	for _, d := range folders {
		info, err := d.Info()
		if err != nil || !d.IsDir() || now.Sub(info.ModTime()) < draftAge {
			continue
		}
		if named == nil {
			if named, err = recoveryCopies(); err != nil {
				return
			}
		}
		if !bytes.Contains(named, []byte(d.Name())) {
			os.RemoveAll(filepath.Join(root, d.Name()))
		}
	}
}

// recoveryCopies returns the text of the documents to recover.
func recoveryCopies() ([]byte, error) {
	all := []byte{'\n'}
	err := filepath.WalkDir(dataPath("Recovery"), func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil || !d.Type().IsRegular() || d.Name() == "lock" {
			return err
		}
		data, err := os.ReadFile(p)
		all = append(all, data...)
		return err
	})
	return all, err
}

// A recovery copy ends with the folder of the document's files, which nothing
// else tells of one not saved.
var folderNote = regexp.MustCompile("\n<!--files:([^\n]*)-->$")

func inRecovery(file string) bool {
	root, err := filepath.EvalSymlinks(dataPath("Recovery"))
	if err != nil {
		return false
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(file))
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(root, dir)
	return err == nil && filepath.IsLocal(rel)
}

// cutFolder takes the folder off what a recovery copy holds.
func cutFolder(data []byte) ([]byte, string) {
	m := folderNote.FindSubmatchIndex(data)
	if m == nil {
		return data, ""
	}
	folder, err := url.PathUnescape(string(data[m[2]:m[3]]))
	if err != nil {
		return data, ""
	}
	return data[:m[0]], folder
}

// fileMessages are what can go wrong with a file.
type fileMessages struct {
	gone, folder, large, notSaved, allNames string
	picture, images                         string
}

func localFileMessages() fileMessages {
	if chinese() {
		return fileMessages{"找不到文件“%s”", "“%s”是文件夹，只能添加文件", "“%s”太大，无法复制（上限 1 GB）", "无法把“%s”放进文件夹“%s”：%v", "文件夹里叫“%s”的文件太多", "无法显示这张图片", "图片"}
	}
	return fileMessages{"There is no file “%s”", "“%s” is a folder: only files can be added", "“%s” is too large to copy (over 1 GB)", "“%s” cannot be put in the folder “%s”: %v", "The folder has too many files named “%s”", "This picture cannot be shown", "Images"}
}

// plainError is why the system refused, without the path the message has.
func plainError(err error) error {
	if e, ok := errors.AsType[*fs.PathError](err); ok {
		return e.Err
	}
	return err
}

// address is how a document names the file at rel, relative to its folder:
// each part of the path percent-encoded, and slashes on every system.
func address(rel string) string {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	if strings.Contains(parts[0], ":") {
		return "./" + strings.Join(parts, "/") // or it reads as a scheme
	}
	return strings.Join(parts, "/")
}

// addressOf names file from a document in folder: relative when it is under
// it, else by its whole path.
func addressOf(folder, file string) string {
	if rel, err := filepath.Rel(folder, file); err == nil && filepath.IsLocal(rel) {
		return address(rel)
	}
	slashed := filepath.ToSlash(file)
	return (&url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(slashed, "/")}).String()
}

// localPath returns the path an address names, relative to the document's
// folder or absolute, and false for one that is no file, as on the web.
func localPath(address string) (string, bool) {
	if inside, ok := richtext.WikiTarget(address); ok {
		name, _, _ := strings.Cut(inside, "|")
		name, _, _ = strings.Cut(name, "#")
		return filepath.FromSlash(strings.TrimSpace(name)), strings.TrimSpace(name) != ""
	}
	u, err := url.Parse(address)
	switch {
	case err != nil:
		// Written by hand, as "100%.png".
		return filepath.FromSlash(address), !strings.Contains(address, "://")
	case strings.EqualFold(u.Scheme, "file") && (u.Host == "" || strings.EqualFold(u.Host, "localhost")):
		p := filepath.FromSlash(u.Path)
		if len(p) > 2 && os.IsPathSeparator(p[0]) && filepath.VolumeName(p[1:]) != "" {
			p = p[1:] // "/C:/a.png"
		}
		return p, p != ""
	case len(u.Scheme) == 1 && filepath.VolumeName(address) != "":
		return filepath.FromSlash(address), true // "C:/a.png"
	case u.Scheme != "" || u.Host != "" || u.Path == "":
		return "", false
	}
	return filepath.FromSlash(u.Path), true
}

// find returns the file an address of the document names, which exists: one
// in its folder, wherever links in that folder point to, or one the user
// picked. It is not to be called on the UI thread for a link between double
// brackets, which it looks for by name in the folder.
func (h *home) find(src string) (string, error) {
	h.mu.Lock()
	folder, picked := h.folder, h.picked
	name, ok := localPath(src)
	known := ok && picked[name]
	h.mu.Unlock()
	if known {
		_, err := os.Stat(name)
		return name, err
	}
	if !ok || folder == "" {
		return "", fs.ErrNotExist
	}
	if rel, err := filepath.Rel(folder, name); filepath.IsAbs(name) && err == nil {
		name = rel
	}
	if !filepath.IsLocal(name) {
		return "", fs.ErrPermission
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return "", err
	}
	defer root.Close()
	info, err := root.Stat(name)
	if _, wiki := richtext.WikiTarget(src); wiki && err != nil {
		if name = findByName(folder, filepath.Base(name)); name == "" {
			return "", err
		}
		info, err = root.Stat(name)
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fs.ErrInvalid
	}
	return filepath.Join(folder, name), nil
}

// findByName returns the first file called name under folder, relative to it,
// within the bounds of listNotes.
func findByName(folder, name string) (found string) {
	files, folders := 0, 0
	_ = filepath.WalkDir(folder, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		case d.IsDir():
			if folders++; p != folder && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules") {
				return fs.SkipDir
			} else if folders > maxNoteFolders {
				return fs.SkipAll
			}
			return nil
		}
		if strings.EqualFold(d.Name(), name) {
			found, _ = filepath.Rel(folder, p)
			return fs.SkipAll
		}
		if files++; files > 10*maxNotes {
			return fs.SkipAll
		}
		return nil
	})
	return found
}

// load is the editor's LoadImage.
func (h *home) load(src string) (ui.ImageSource, error) {
	if strings.HasPrefix(src, "https://") {
		return fetchPhoto(src)
	}
	file, err := h.find(src)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	return decodePhoto(f)
}

var reservedName = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9¹²³]|lpt[0-9¹²³])(\.|$)`)

// safeName is name as every system takes it for a file's: without a path, nor
// what Windows refuses.
func safeName(name string) string {
	name = path.Base(strings.ReplaceAll(name, `\`, "/"))
	name = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f || r == utf8.RuneError || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.TrimRight(strings.TrimSpace(name), ". ")
	if name == "" {
		return "file"
	}
	if reservedName.MatchString(name) {
		name = "_" + name
	}
	ext := path.Ext(name)
	if len(ext) > 20 {
		ext = ""
	}
	stem := strings.TrimSuffix(name, ext)
	for len(stem)+len(ext) > 200 { // names are 255 bytes at most, and it may get a number
		_, n := utf8.DecodeLastRuneInString(stem)
		stem = stem[:len(stem)-n]
	}
	return stem + ext
}

// source is a file to copy: bytes, or a file on disk.
type source struct {
	size int64
	open func() (io.ReadCloser, error)
}

func sourceOf(data []byte) source {
	return source{int64(len(data)), func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil }}
}

func sourceFile(file string) (source, error) {
	m, name := localFileMessages(), filepath.Base(file)
	info, err := os.Stat(file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return source{}, &mdeditor.FileError{Err: fmt.Errorf(m.gone, name)}
	case err != nil:
		return source{}, &mdeditor.FileError{Err: err}
	case info.IsDir():
		return source{}, &mdeditor.FileError{Err: fmt.Errorf(m.folder, name)}
	case !info.Mode().IsRegular():
		return source{}, &mdeditor.FileError{Err: fmt.Errorf(m.gone, name)}
	case info.Size() > maxFile:
		return source{}, &mdeditor.FileError{Err: fmt.Errorf(m.large, name)}
	}
	return source{info.Size(), func() (io.ReadCloser, error) {
		f, err := os.Open(file)
		if err != nil {
			return nil, &mdeditor.FileError{Err: err}
		}
		return f, nil
	}}, nil
}

// stopReader reads until ctx is done.
type stopReader struct {
	ctx context.Context
	r   io.Reader
}

func (s stopReader) Read(p []byte) (int, error) {
	if err := s.ctx.Err(); err != nil {
		return 0, err
	}
	return s.r.Read(p)
}

// putFile puts src in the folder dir under root as name, and returns the name
// it got, relative to root: a file there already with what src has is that
// one, and one with something else is left alone, src taking the next name
// free, "name-2.png".
func putFile(ctx context.Context, root *os.Root, dir, name string, src source) (string, error) {
	if dir != "." {
		if err := root.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for n := 1; n < 10000; n++ {
		if n > 1 {
			name = fmt.Sprintf("%s-%d%s", stem, n, ext)
		}
		rel := filepath.Join(dir, name)
		out, err := root.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			info, there := root.Stat(rel)
			if there != nil {
				if _, link := root.Lstat(rel); link == nil {
					continue // a link to nothing, or out of the folder
				}
				return "", err
			}
			if info.Mode().IsRegular() && info.Size() == src.size {
				same, err := sameContent(ctx, root, rel, src)
				if err != nil {
					return "", err
				}
				if same {
					return rel, nil
				}
			}
			continue
		}
		err = copyTo(ctx, out, src)
		if closing := out.Close(); err == nil {
			err = closing
		}
		if err != nil {
			root.Remove(rel)
			return "", err
		}
		return rel, nil
	}
	return "", fmt.Errorf(localFileMessages().allNames, stem+ext)
}

func copyTo(ctx context.Context, out io.Writer, src source) error {
	in, err := src.open()
	if err != nil {
		return err
	}
	defer in.Close()
	n, err := io.Copy(out, stopReader{ctx, io.LimitReader(in, maxFile+1)})
	if err == nil && n > maxFile {
		err = errors.New("the file grew too large")
	}
	return err
}

func sameContent(ctx context.Context, root *os.Root, rel string, src source) (bool, error) {
	there, err := root.Open(rel)
	if err != nil {
		return false, nil // unreadable, so not known to be the same
	}
	defer there.Close()
	in, err := src.open()
	if err != nil {
		return false, err
	}
	defer in.Close()
	a, b := make([]byte, 64<<10), make([]byte, 64<<10)
	for {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		n, errA := io.ReadFull(there, a)
		m, errB := io.ReadFull(in, b)
		if !bytes.Equal(a[:n], b[:m]) {
			return false, nil
		}
		if errA != nil || errB != nil {
			ended := func(err error) bool { return err == io.EOF || err == io.ErrUnexpectedEOF }
			return ended(errA) && ended(errB), nil
		}
	}
}

// store puts f in folder, as the user typed it, or leaves it where it is
// without one, and returns how the document names it.
func (h *home) store(ctx context.Context, f mdeditor.ImageFile, folder string) (string, error) {
	base := h.at()
	src := sourceOf(f.Data)
	if f.Data == nil {
		var err error
		if src, err = sourceFile(f.Path); err != nil {
			return "", err
		}
		if folder == "" {
			h.pick(f.Path)
			return addressOf(base, f.Path), nil
		}
	}
	dir := filepath.FromSlash(folder)
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(base, dir)
	}
	failed := func(err error) error {
		if _, ofFile := errors.AsType[*mdeditor.FileError](err); ofFile || errors.Is(err, context.Canceled) {
			return err
		}
		return fmt.Errorf(localFileMessages().notSaved, f.Name, dir, plainError(err))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", failed(err)
	}
	// From here no name leads out of the folder chosen.
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", failed(err)
	}
	defer root.Close()
	name, err := putFile(ctx, root, ".", safeName(f.Name), src)
	if err != nil {
		return "", failed(err)
	}
	file := filepath.Join(dir, name)
	h.pick(file)
	return addressOf(base, file), nil
}

func (h *home) images(ctx context.Context, files []mdeditor.ImageFile, folder string) ([]mdeditor.Image, error) {
	images := make([]mdeditor.Image, len(files))
	var failed []error
	for i, f := range files {
		address, err := h.store(ctx, f, folder)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			failed = append(failed, err)
			continue
		}
		images[i] = mdeditor.Image{Name: f.Name, URL: address}
	}
	return images, errors.Join(failed...)
}

func (h *home) files(ctx context.Context, paths []string, folder string) ([]mdeditor.File, error) {
	links := make([]mdeditor.File, len(paths))
	var failed []error
	for i, p := range paths {
		address, err := h.store(ctx, mdeditor.ImageFile{Name: filepath.Base(p), Path: p}, folder)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			failed = append(failed, err)
			continue
		}
		links[i] = mdeditor.File{Name: filepath.Base(p), URL: address}
	}
	return links, errors.Join(failed...)
}

// carry brings the files the document text names from the folder from to the
// folder to, where it is now, and returns the addresses to change: those of
// files whose name another file has there. Documents it links to, and files
// outside from, stay, named from the new folder. Files that are there already
// are left, so carrying twice does no more.
func carry(from, to string, references []string) (map[string]string, error) {
	changes := map[string]string{}
	if from == "" || sameFolder(from, to) {
		return changes, nil
	}
	old, err := os.OpenRoot(from)
	if errors.Is(err, fs.ErrNotExist) {
		return changes, nil // nothing was ever put there
	} else if err != nil {
		return nil, err
	}
	defer old.Close()
	root, err := os.OpenRoot(to)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	for _, r := range references {
		name, ok := localPath(r)
		if _, done := changes[r]; done || !ok || filepath.IsAbs(name) || strings.HasPrefix(r, "#") {
			continue
		}
		inside, wiki := richtext.WikiTarget(r)
		if !filepath.IsLocal(name) || !wiki && slices.Contains([]string{".md", ".markdown"}, strings.ToLower(filepath.Ext(name))) {
			if file := filepath.Join(from, name); !wiki {
				if info, err := os.Stat(file); err == nil && info.Mode().IsRegular() {
					changes[r] = pointTo(to, file) + suffix(r)
				}
			}
			continue
		}
		info, err := old.Stat(name)
		if err != nil && wiki {
			if name = findByName(from, filepath.Base(name)); name != "" {
				info, err = old.Stat(name)
			}
		}
		if err != nil || !info.Mode().IsRegular() {
			continue // it was missing before too
		}
		if info.Size() > maxFile {
			if !wiki {
				changes[r] = pointTo(to, filepath.Join(from, name)) + suffix(r)
			}
			continue
		}
		at, err := putFile(context.Background(), root, filepath.Dir(name), filepath.Base(name), source{info.Size(), func() (io.ReadCloser, error) { return old.Open(name) }})
		if err != nil {
			return nil, fmt.Errorf(localFileMessages().notSaved, filepath.Base(name), to, plainError(err))
		}
		if at == name {
			continue
		}
		if wiki {
			_, size, sized := strings.Cut(inside, "|")
			changes[r] = richtext.WikiLink(filepath.ToSlash(at))
			if sized {
				changes[r] += "|" + size
			}
		} else {
			changes[r] = address(at) + suffix(r)
		}
	}
	return changes, nil
}

// suffix is what follows the path in an address, as "#part".
func suffix(address string) string {
	if i := strings.IndexAny(address, "?#"); i >= 0 {
		return address[i:]
	}
	return ""
}

// pointTo names file from folder, by "../" too when they are on one disk.
func pointTo(folder, file string) string {
	if rel, err := filepath.Rel(folder, file); err == nil {
		return address(rel)
	}
	return addressOf(folder, file)
}

func sameFolder(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	y, err := os.Stat(b)
	return err == nil && os.SameFile(x, y)
}

// references are the addresses a document names.
func references(doc *mdeditor.Document) (all []string) {
	doc.RewriteReferences(func(r mdeditor.Reference) string {
		all = append(all, r.URL)
		return r.URL
	})
	return all
}

func rewrite(doc *mdeditor.Document, changes map[string]string) {
	doc.RewriteReferences(func(r mdeditor.Reference) string {
		if to, ok := changes[r.URL]; ok {
			return to
		}
		return r.URL
	})
}

// takeAlong has the files f names in the folder to, which it is being saved
// in, and returns f naming them there. An error fails the save: a document is
// not saved without its pictures.
func takeAlong(f file, to string) (file, error) {
	if f.folder == "" || sameFolder(f.folder, to) {
		return f, nil
	}
	raw := ui.NewTextBuffer("")
	raw.Restore(f.text)
	doc := mdeditor.NewDocument(raw.String())
	changes, err := carry(f.folder, to, references(doc))
	if err != nil || len(changes) == 0 {
		return f, err
	}
	b, err := mdeditor.NewBindingWithSource(doc, raw)
	if err != nil {
		return f, nil // its source is edited as text, and stays as written
	}
	rewrite(doc, changes)
	f.text, err = b.Snapshot()
	return f, err
}

// follow moves the editor to the folder of file, which its document was saved
// in or moved to, with the files that are not there yet. done runs on the UI
// thread, with whether the document changed.
func (h *home) follow(file string, post func(func()), done func(rewritten bool, err error)) {
	to := filepath.Dir(file)
	h.mu.Lock()
	h.path = file
	from := h.folder
	h.mu.Unlock()
	if h.moving || from == to {
		return
	}
	h.moving = true
	rewritten := false
	var step func(had []string)
	step = func(had []string) {
		var names []string
		if h.doc != nil {
			names = references(h.doc)
		}
		if had != nil && !slices.ContainsFunc(names, func(n string) bool { return !slices.Contains(had, n) }) {
			h.mu.Lock()
			h.folder = to
			now := h.path
			h.mu.Unlock()
			h.moving = false
			if h.moved != nil {
				h.moved(to)
			}
			h.view.SetImageBase(to)
			done(rewritten, nil)
			if filepath.Dir(now) != to { // saved elsewhere again meanwhile
				h.follow(now, post, done)
			}
			return
		}
		go func() {
			changes, err := carry(from, to, names)
			post(func() {
				if err != nil {
					// The files are where they were: the editor goes on
					// showing them from there.
					h.moving = false
					done(rewritten, err)
					return
				}
				if len(changes) > 0 && h.doc != nil {
					rewritten = true
					rewrite(h.doc, changes)
					for _, now := range changes {
						names = append(names, now)
					}
				}
				step(append(names, "")) // again, for what was added meanwhile
			})
		}()
	}
	step(nil)
}

// addFiles has the editor take files, and show and open those it names.
func addFiles(o *mdeditor.Options, doc *mdeditor.Document, h *home) {
	report := o.OnError
	h.report = report
	doc.SetImageSettings(readSettings())
	o.OnImageSettings = func(s mdeditor.ImageSettings) {
		if err := writeSettings(s); err != nil {
			report(err)
		}
	}
	o.ImageBase = h.base()
	o.LoadImage, o.ImageStore, o.FileStore = h.load, h.images, h.files
	o.ImagePicker = pickPhoto(h, func() mdeditor.ImageSettings { s, _ := doc.ImageSettings(); return s })
	o.Media = openMedia(h)
	c := ui.Current()
	background := func(work func() error) {
		go func() {
			if err := work(); err != nil {
				c.Post(func() { report(err) })
			}
		}()
	}
	o.OpenMarkdown = func(path string) {
		background(func() error { _, err := documents.Open(path); return err })
	}
	o.OpenLocalLink = func(link string) {
		background(func() error {
			file, err := h.linked(link)
			if err != nil {
				return err
			}
			switch strings.ToLower(filepath.Ext(file)) {
			case ".md", ".markdown":
				_, err := documents.Open(file)
				return err
			}
			// Shown in its folder: a document's link must not run a program.
			return mygo.Shell.RevealItem(file)
		})
	}
	o.DownloadImage = func(image mdeditor.Image) {
		background(func() error { return h.saveCopy(image) })
	}
}

// linked returns the file a link clicked names. Unlike a picture, which is read
// as it shows, it may be anywhere: the user asked for it.
func (h *home) linked(link string) (string, error) {
	name, ok := localPath(link)
	if !ok {
		return "", fmt.Errorf(localFileMessages().gone, link)
	}
	file := name
	if !filepath.IsAbs(name) {
		file = filepath.Join(h.at(), name)
	}
	if volume := filepath.VolumeName(file); strings.HasPrefix(volume, `\\`) && !strings.HasPrefix(h.at(), volume) {
		// Asking a server for a file tells it who the user is.
		return "", fmt.Errorf(localFileMessages().gone, file)
	}
	if _, err := os.Stat(file); err != nil {
		return "", fmt.Errorf(localFileMessages().gone, file)
	}
	return file, nil
}

// saveCopy asks where to save a copy of a picture, and saves it.
func (h *home) saveCopy(image mdeditor.Image) error {
	file, err := h.find(image.URL)
	if err != nil {
		return fmt.Errorf(localFileMessages().gone, image.Name)
	}
	src, err := sourceFile(file)
	if err != nil {
		return err
	}
	to, err := mygo.Dialog.Save(mygo.SaveDialogOptions{DefaultPath: filepath.Base(file)})
	if err != nil || to == "" || sameFile(to, file) {
		return err
	}
	return mygo.WriteFileSafely(to, func(w io.Writer) error { return copyTo(context.Background(), w, src) })
}

func sameFile(a, b string) bool {
	x, err := os.Stat(a)
	if err != nil {
		return false
	}
	y, err := os.Stat(b)
	return err == nil && os.SameFile(x, y)
}

// The settings of pictures are the user's, for every document: a folder is
// kept as typed, relative to each document's.

func readSettings() mdeditor.ImageSettings {
	s := mdeditor.ImageSettings{CopyDropped: true, NameByContent: true, PasteWithoutAsking: true}
	if data, err := os.ReadFile(dataPath("images.json")); err == nil {
		kept := s
		if json.Unmarshal(data, &kept) == nil {
			return kept
		}
	}
	return s
}

func writeSettings(s mdeditor.ImageSettings) error { return writeJSON(dataPath("images.json"), s) }

func writeJSON(file string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	return mygo.WriteFileSafely(file, func(w io.Writer) error { _, err := w.Write(data); return err })
}

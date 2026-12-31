package mdeditor

import (
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// The pictures of a document are the app's to read (Options.LoadImage), as
// they come into view and off the UI thread. They are kept beside the document
// and not in it, so that showing one is no edit: the document's version, its
// undo and its Markdown stay as they are. Beyond a budget, those not seen for
// the longest go, and are read again when a frame shows them in view: rows are
// laid out beyond its edges too, and reading for those what there is no room to
// keep would never end.

const (
	// imageBudget is how many bytes of pixels are kept, but for the pictures
	// in view, which all are.
	imageBudget = 192 << 20
	// imageReaders is how many pictures of files are read at a time, which
	// takes decoding, and remoteReaders how many of the web, which is mostly
	// waiting. imageQueue is how many wait: past it those asked for first,
	// scrolled out of view since, are left.
	imageReaders  = 3
	remoteReaders = 16
	imageQueue    = 256
	// A picture not read yet, or that cannot be, shows its name in a box of
	// this size.
	imageNoteWidth, imageNoteHeight = 240, 40
	// One given a width no more than this, as an avatar, and no height keeps
	// the room of a square.
	imageSquare = 128
)

type imageStatus uint8

const (
	imageUnread imageStatus = iota
	imageReading
	imageShown
	imageUnreadable
)

type loadedImage struct {
	status imageStatus
	source ui.ImageSource
	// width and height outlive the picture, so that nothing moves as it is
	// read again.
	width, height float32
	bytes, used   int64
}

type waitingImage struct {
	url   string
	batch int
}

type imageLoader struct {
	images map[string]*loadedImage
	// dropped are the addresses of those let go of for the budget.
	dropped map[string]bool
	// arrived says pictures were read since the last frame, which gives them
	// their room and so moves others out of view.
	arrived bool
	// waiting are the pictures to read, in the order asked for. Those asked
	// for since the last one was read are of one batch, as all of a paragraph
	// are: the last batch, what is in view, is read first, from its start.
	waiting    []waitingImage
	batch      int
	reading    int // of files
	fetching   int // of the web
	bytes      int64
	clock      int64
	budget     int64 // imageBudget, less in tests
	generation int
	version    *ui.Signal[int]
	// schemes are the addresses the <picture>s show.
	schemes map[schemeKey]string
}

func (l *imageLoader) init() {
	l.images, l.dropped, l.budget = map[string]*loadedImage{}, map[string]bool{}, imageBudget
	l.version = ui.NewSignal(0).OwnedWrite()
}

// loads reports whether the picture of a is read by Options.LoadImage.
func (state *editorState) loads(a *richtext.Attachment) bool {
	if state.opts.LoadImage == nil || a == nil || a.Kind != richtext.ImageObject || a.URL == "" || a.Image != nil || a.Draw != nil {
		return false
	}
	media, _ := mediaKind(a.URL)
	return !media
}

// wikiWidth is the width a picture written ![[picture.png|300]] is given, and
// zero without one.
func wikiWidth(url string) float32 {
	inside, ok := richtext.WikiTarget(url)
	if !ok {
		return 0
	}
	_, size, _ := strings.Cut(inside, "|")
	size, _, _ = strings.Cut(size, "x")
	n, err := strconv.ParseUint(strings.TrimSpace(size), 10, 13)
	if err != nil {
		return 0
	}
	return float32(n)
}

// picture is the editor's EditorOptions.Picture.
func (state *editorState) picture(a *richtext.Attachment) (ui.ImageSource, float32, float32) {
	if state.opts.LoadImage == nil {
		return nil, 0, 0
	}
	if !state.loads(a) {
		if a.URL != "" && a.Image == nil && a.Draw == nil {
			return nil, imageNoteWidth, imageNoteHeight // a video no player shows
		}
		return nil, 0, 0
	}
	url, hidden := state.schemePicture(a)
	if hidden {
		return nil, -1, -1
	}
	img := state.loader.images[url]
	if !state.loader.dropped[url] { // else imagesShown has it read, once in view
		img = state.askImage(url)
	}
	w, h := img.width, img.height
	if w <= 0 || h <= 0 {
		if a.Width > 0 && a.Width <= imageSquare && a.Height <= 0 {
			return nil, a.Width, a.Width
		}
		return nil, imageNoteWidth, imageNoteHeight
	}
	if want := wikiWidth(a.URL); want > 0 {
		w, h = want, h*want/w
	}
	return img.source, w, h
}

// withPicture returns a with the picture read for it, asking for it when it is
// not there: a itself when it has its own or there is none.
func (state *editorState) withPicture(a *richtext.Attachment) *richtext.Attachment {
	if !state.loads(a) {
		return a
	}
	url, _ := state.schemePicture(a)
	img := state.askImage(url)
	if img.source == nil {
		return a
	}
	shown := *a
	shown.Image = img.source
	return &shown
}

// askImage returns what is known of the picture at url, and has it read when
// it is not.
func (state *editorState) askImage(url string) *loadedImage {
	l := &state.loader
	img := l.images[url]
	if img == nil {
		img = &loadedImage{}
		l.images[url] = img
	}
	l.clock++
	img.used = l.clock
	if img.status == imageUnread {
		if len(l.waiting) >= imageQueue {
			if l.waiting[0].batch == l.batch {
				return img // asked for again as those before it are read
			}
			l.images[l.waiting[0].url].status = imageUnread
			l.waiting = l.waiting[1:]
		}
		img.status = imageReading
		delete(l.dropped, url)
		l.waiting = append(l.waiting, waitingImage{url, l.batch})
		state.readImages()
	}
	return img
}

// nextImage returns which of those waiting is to be read next, or -1: the
// first of the last batch that there is a reader for.
func (l *imageLoader) nextImage() int {
	next := -1
	for i := len(l.waiting) - 1; i >= 0; i-- {
		w := l.waiting[i]
		if next >= 0 && w.batch != l.waiting[next].batch {
			break
		}
		if remoteMedia(w.url) && l.fetching < remoteReaders || !remoteMedia(w.url) && l.reading < imageReaders {
			next = i
		}
	}
	return next
}

// readImages starts reading the pictures asked for last, which are those in
// view.
func (state *editorState) readImages() {
	l := &state.loader
	for {
		next := l.nextImage()
		if next < 0 {
			return
		}
		url := l.waiting[next].url
		l.waiting = slices.Delete(l.waiting, next, next+1)
		if remoteMedia(url) {
			l.fetching++
		} else {
			l.reading++
		}
		load, generation := state.opts.LoadImage, l.generation
		c := state.c
		go func() {
			source, err := load(url)
			c.Post(func() {
				if generation == l.generation {
					state.imageRead(url, source, err)
				}
			})
		}()
	}
}

func (state *editorState) imageRead(url string, source ui.ImageSource, err error) {
	l := &state.loader
	l.batch++
	if remoteMedia(url) {
		l.fetching--
	} else {
		l.reading--
	}
	img := l.images[url]
	if err != nil || source == nil {
		// The box with its name says which one it is: a document of someone
		// else's may name many that are not there.
		img.status = imageUnreadable
		img.width, img.height = 0, 0
	} else {
		img.status, img.source = imageShown, source
		img.width, img.height = ui.ImageSize(source)
		img.bytes = 64 << 10 // a drawing's
		if b, ok := source.(*ui.Bitmap); ok && b != nil {
			img.bytes = b.Bytes()
		}
		l.bytes += img.bytes
		l.arrived = true
		state.dropImages(state.doc.VisibleParagraphs())
	}
	l.version.Set(l.version.Peek() + 1)
	state.readImages()
}

// dropImages lets go of the pictures not seen for the longest, until the rest
// is within the budget, but for those in boxes, the paragraphs in view.
func (state *editorState) dropImages(boxes []richtext.ParagraphBox) {
	l := &state.loader
	if l.bytes <= l.budget {
		return
	}
	inView := map[string]bool{}
	state.eachPicture(boxes, func(url string) { inView[url] = true })
	for l.bytes > l.budget {
		var oldest *loadedImage
		var address string
		for url, img := range l.images {
			if img.source != nil && !inView[url] && img.used != l.clock && (oldest == nil || img.used < oldest.used) {
				oldest, address = img, url
			}
		}
		if oldest == nil {
			return
		}
		l.bytes -= oldest.bytes
		oldest.source, oldest.bytes, oldest.status = nil, 0, imageUnread
		l.dropped[address] = true
	}
}

// eachPicture calls add with the addresses of the pictures in boxes.
func (state *editorState) eachPicture(boxes []richtext.ParagraphBox, add func(url string)) {
	text := ui.Untrack(state.doc.Text)
	for _, box := range boxes {
		state.pagePictures(box.Index, add)
		start, end := text.ParagraphRange(box.Start)
		for _, run := range text.Runs(start, end) {
			if a := run.Attributes.Attachment; a != nil {
				url, _ := state.schemePicture(a)
				add(url)
			}
		}
	}
}

// imagesShown follows a frame that shows boxes: the pictures let go of that are
// back in view are read again, and those just read count against the budget as
// they are laid out.
func (state *editorState) imagesShown(boxes []richtext.ParagraphBox) {
	l := &state.loader
	if l.arrived {
		l.arrived = false
		state.dropImages(boxes)
	}
	if len(l.dropped) == 0 {
		return
	}
	state.eachPicture(boxes, func(url string) {
		if l.dropped[url] {
			state.askImage(url)
		}
	})
}

// reloadImages has every picture read again, as where the document is changed;
// failed alone has those that could not be, as files were added.
func (state *editorState) reloadImages(failed bool) {
	l := &state.loader
	if !failed {
		l.generation++
		l.waiting, l.reading, l.fetching, l.bytes = nil, 0, 0, 0
		clear(l.dropped)
	}
	for _, img := range l.images {
		if !failed || img.status == imageUnreadable {
			img.source, img.bytes, img.status = nil, 0, imageUnread
		}
	}
	l.version.Set(l.version.Peek() + 1)
}

// SetImageBase gives the editor another Options.ImageBase, as the document is
// saved for the first time or in another folder: pictures, videos and sounds
// are read again from there.
func (v View) SetImageBase(dir string) {
	s := v.state
	if s == nil || s.opts.ImageBase == dir {
		return
	}
	s.opts.ImageBase = dir
	for src, p := range s.stands.players {
		if p == nil {
			delete(s.stands.players, src)
		}
	}
	s.reloadImages(false)
	s.respan()
}

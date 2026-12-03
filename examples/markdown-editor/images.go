package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
	"github.com/egoist/mygo/ui/richtext"
)

const maxImageBytes = 20 << 20

// imageStore loads the images a document names, off the UI thread, and gives
// each attachment its picture once it is there. Until then, and for an image
// that cannot be loaded, an attachment shows a labeled placeholder of its
// size, so the layout does not move when the picture arrives.
//
// Everything but fetch runs on the UI thread. A nil fetch loads nothing,
// which keeps tests off the network and the disk.
type imageStore struct {
	fetch    func(url string) ([]byte, error)
	images   map[string]ui.ImageSource
	state    map[string]loadState
	done     chan loadedImage
	scanned  map[*mdeditor.Document]uint64
	scanning bool
}

type loadState uint8

const (
	loading loadState = iota + 1
	loaded
	failed
)

type loadedImage struct {
	url   string
	image ui.ImageSource
	err   error
}

// placeholderSize remembers the size an attachment had before its placeholder
// gave it one, so that the picture can take the size the document asked for.
type placeholderSize struct{ w, h float32 }

func newImageStore() *imageStore {
	return &imageStore{
		images:  map[string]ui.ImageSource{},
		state:   map[string]loadState{},
		done:    make(chan loadedImage, 16),
		scanned: map[*mdeditor.Document]uint64{},
	}
}

// pump runs once per build: it takes the pictures that arrived, starts the
// loads that documents newly ask for, and paints the attachments again when
// something arrived.
func (s *imageStore) pump(services ui.Services, docs []*mdeditor.Document) {
	arrived := false
	for {
		select {
		case result := <-s.done:
			if result.err != nil {
				s.state[result.url] = failed
				fmt.Fprintf(os.Stderr, "markdown-editor: image %s: %v\n", result.url, result.err)
				continue
			}
			s.images[result.url], s.state[result.url] = result.image, loaded
			arrived = true
		default:
			s.scan(services, docs, arrived)
			return
		}
	}
}

func (s *imageStore) scan(services ui.Services, docs []*mdeditor.Document, arrived bool) {
	for _, doc := range docs {
		version := doc.Rich().Version()
		if !arrived && s.scanned[doc] == version {
			continue
		}
		s.scanned[doc] = version
		text := doc.Text()
		for _, run := range text.Runs(0, text.Len()) {
			if at := run.Attributes.Attachment; at != nil && at.Image == nil {
				s.request(services, at.URL)
			}
		}
		if arrived {
			restoreDemoImage(doc, s)
			s.scanned[doc] = doc.Rich().Version()
		}
	}
}

func (s *imageStore) request(services ui.Services, url string) {
	if s.fetch == nil || url == "" || url == "editor-preview.png" || s.state[url] != 0 {
		return
	}
	s.state[url] = loading
	fetch, done := s.fetch, s.done
	go func() {
		data, err := fetch(url)
		var image ui.ImageSource
		if err == nil {
			image, err = ui.DecodeImage(data)
		}
		done <- loadedImage{url: url, image: image, err: err}
		services.Invalidate()
	}()
}

// fetchImage reads an image from the web or from a file below the working
// directory. Markdown is not trusted with other paths.
func fetchImage(url string) ([]byte, error) {
	var body io.ReadCloser
	switch {
	case strings.HasPrefix(url, "https://") || strings.HasPrefix(url, "http://"):
		client := http.Client{Timeout: 15 * time.Second}
		response, err := client.Get(url)
		if err != nil {
			return nil, err
		}
		if response.StatusCode != http.StatusOK {
			response.Body.Close()
			return nil, fmt.Errorf("%s", response.Status)
		}
		body = response.Body
	case strings.Contains(url, "://") || strings.HasPrefix(url, "#"):
		return nil, errors.New("unsupported address")
	default:
		name := filepath.FromSlash(path.Clean(strings.SplitN(url, "?", 2)[0]))
		if filepath.IsAbs(name) || name == ".." || strings.HasPrefix(name, ".."+string(filepath.Separator)) {
			return nil, errors.New("path is outside the working directory")
		}
		file, err := os.Open(name)
		if err != nil {
			return nil, err
		}
		body = file
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, maxImageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxImageBytes {
		return nil, errors.New("image is larger than 20 MB")
	}
	return data, nil
}

// paintDemoImages gives every picture-less attachment its drawing: the sample
// preview, the picture the store has loaded, or a placeholder.
func paintDemoImages(doc *mdeditor.Document, images *imageStore) {
	if doc == nil {
		return
	}
	rich := doc.Rich()
	rich.Edit(func(e *richtext.Edit) {
		for i, run := range e.Text().Runs(0, e.Text().Len()) {
			at := run.Attributes.Attachment
			if at == nil || at.Image != nil {
				continue
			}
			cloned := *at
			switch picture := images.picture(at.URL); {
			case at.URL == "editor-preview.png":
				if at.Draw != nil {
					continue
				}
				cloned.Width, cloned.Height = 560, 320
				cloned.Draw = drawEditorPreview
			case picture != nil:
				cloned.Image, cloned.Draw = picture, nil
				if size, ok := at.Data.(placeholderSize); ok {
					cloned.Width, cloned.Height, cloned.Data = size.w, size.h, nil
				}
			case at.Draw != nil:
				continue
			default:
				placeholderImage(&cloned)
			}
			attrs := run.Attributes
			attrs.Attachment = &cloned
			e.ReplaceString(i, i+1, string(richtext.ObjectReplacement), attrs)
		}
	})
}

func (s *imageStore) picture(url string) ui.ImageSource {
	if s == nil {
		return nil
	}
	return s.images[url]
}

func drawEditorPreview(p *ui.Painter, r ui.Rect) {
	p.Clip(r, 8, func() {
		p.Fill(r, ui.Hex("#172235"), 8)
		p.Fill(ui.Rect{X: r.X + r.W/2, Y: r.Y, W: r.W / 2, H: r.H}, ui.Hex("#176479").Alpha(0.55), 8)
		title := ui.ShapeText("Markdown\nEditor Preview", ui.Font{Size: r.H * 0.15, Weight: 700, LineHeight: 1.1}, r.W-48)
		_, th := title.Size()
		p.TextLayout(title, r.X+24, r.Y+r.H*0.28-th/4, ui.RGB(255, 255, 255))
		subtitle := ui.ShapeText("Resize or align this image", ui.Font{Size: r.H * 0.07, Weight: 700}, r.W-48)
		p.TextLayout(subtitle, r.X+24, r.Y+r.H*0.70, ui.RGB(255, 255, 255))
		if r.H > 120 {
			note := ui.ShapeText("Choose Replace to use your own image", ui.Font{Size: r.H * 0.05}, r.W-48)
			p.TextLayout(note, r.X+24, r.Y+r.H*0.85, cMuted())
		}
	})
}

// placeholderImage draws an image that is not loaded, or cannot be, as a
// labeled box: a small pill for shields, a square when only a width is set,
// and a card for anything else. The attachment keeps its own size in Data.
func placeholderImage(at *richtext.Attachment) {
	label := at.Name
	if label == "" {
		label = path.Base(at.URL)
	}
	at.Data = placeholderSize{at.Width, at.Height}
	fill := ui.Hex("#30363d")
	badge := strings.Contains(at.URL, "img.shields.io")
	switch {
	case at.Width > 0 && at.Height > 0:
	case badge:
		at.Width, at.Height = float32(16+7*len([]rune(label))), 20
	case at.Width > 0:
		at.Height = at.Width
	default:
		at.Width, at.Height = 640, 360
	}
	at.Draw = func(p *ui.Painter, r ui.Rect) {
		radius := min(r.H/2, 8)
		p.Clip(r, radius, func() {
			p.Fill(r, fill, radius)
			size := float32(14)
			if badge {
				size = 11
			}
			text := ui.ShapeText(label, ui.Font{Size: size, Weight: 600}, max(r.W-16, 1))
			tw, th := text.Size()
			p.TextLayout(text, r.X+(r.W-tw)/2, r.Y+(r.H-th)/2, ui.RGB(255, 255, 255))
		})
	}
}

package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	_ "golang.org/x/image/webp"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
)

// photoLimit is the largest file read as a picture, and drawingLimit as a
// drawing, whose shapes take far more than their source.
const photoLimit, drawingLimit = 48 << 20, 8 << 20

var errPhoto = errors.New("unsupported image file")

// decodePhoto reads a picture, off the UI thread. It limits both the file and
// the dimensions before allocating a bitmap.
func decodePhoto(f *os.File) (ui.ImageSource, error) {
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > photoLimit {
		return nil, errPhoto
	}
	return readPhoto(f)
}

// readPhoto decodes the picture or the drawing r holds.
func readPhoto(r io.Reader) (ui.ImageSource, error) {
	data, err := io.ReadAll(io.LimitReader(r, photoLimit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > photoLimit {
		return nil, errPhoto
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		if len(data) > drawingLimit {
			return nil, errPhoto
		}
		return ui.ParseSVG(data)
	}
	if cfg.Height <= 0 || cfg.Width <= 0 || cfg.Width > 64000000/cfg.Height {
		return nil, errors.New("unsupported image dimensions")
	}
	if moving, ok := ui.DecodeAnimatedGIF(data); ok {
		return moving, nil
	}
	return ui.DecodeBitmapScaled(data, 2048)
}

var web = http.Client{Timeout: 20 * time.Second}

// fetchPhoto reads a picture of the web, as those of a project's page are.
func fetchPhoto(address string) (ui.ImageSource, error) {
	request, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	// Some hosts, as imgur, refuse Go's own name.
	request.Header.Set("User-Agent", "mygo-block-editor")
	response, err := web.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, errors.New(response.Status)
	}
	return readPhoto(response.Body)
}

// pickPhoto asks for a picture, which goes where dropped ones do.
func pickPhoto(h *home, settings func() mdeditor.ImageSettings) mdeditor.ImagePicker {
	return func(ctx context.Context) (mdeditor.Image, error) {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Filters: []mygo.FileFilter{{Name: localFileMessages().images, Extensions: []string{"png", "jpg", "jpeg", "gif", "webp", "svg"}}}})
		if err != nil || len(paths) == 0 {
			return mdeditor.Image{}, err
		}
		if err := ctx.Err(); err != nil {
			return mdeditor.Image{}, err
		}
		return h.picture(ctx, paths[0], settings())
	}
}

// picture adds the picture at file, copied beside the document unless it is
// in its folder already or the user links files.
func (h *home) picture(ctx context.Context, file string, s mdeditor.ImageSettings) (mdeditor.Image, error) {
	f, err := os.Open(file)
	if err != nil {
		return mdeditor.Image{}, err
	}
	if _, err := decodePhoto(f); err != nil {
		return mdeditor.Image{}, errors.New(localFileMessages().picture)
	}
	folder := s.Folder
	if folder == "" {
		folder = "assets"
	}
	if rel, err := filepath.Rel(h.at(), file); !s.CopyDropped || err == nil && filepath.IsLocal(rel) {
		folder = ""
	}
	name := filepath.Base(file)
	address, err := h.store(ctx, mdeditor.ImageFile{Name: name, Path: file}, folder)
	return mdeditor.Image{Name: name, URL: address}, err
}

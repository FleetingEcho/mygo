package main

import (
	"context"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
)

// decodePhoto reads a picture, off the UI thread. It limits both the file and
// the dimensions before allocating a bitmap.
func decodePhoto(f *os.File) (ui.ImageSource, error) {
	defer f.Close()
	const limit, drawing = 48 << 20, 8 << 20
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("unsupported image file")
	}
	svg := strings.EqualFold(filepath.Ext(f.Name()), ".svg")
	if svg && info.Size() > drawing {
		return nil, errors.New("unsupported drawing")
	}
	if !svg {
		cfg, _, err := image.DecodeConfig(f)
		if err != nil {
			return nil, err
		}
		if cfg.Height <= 0 || cfg.Width <= 0 || cfg.Width > 64000000/cfg.Height {
			return nil, errors.New("unsupported image dimensions")
		}
		if _, err = f.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
	}
	data, err := io.ReadAll(io.LimitReader(f, limit))
	if err != nil {
		return nil, err
	}
	if svg {
		return ui.ParseSVG(data)
	}
	if moving, ok := ui.DecodeAnimatedGIF(data); ok {
		return moving, nil
	}
	return ui.DecodeBitmapScaled(data, 2048)
}

// pickPhoto asks for a picture, which goes where dropped ones do.
func pickPhoto(h *home, settings func() mdeditor.ImageSettings) mdeditor.ImagePicker {
	return func(ctx context.Context) (mdeditor.Image, error) {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Filters: []mygo.FileFilter{{Name: localFileMessages().images, Extensions: []string{"png", "jpg", "jpeg", "gif", "svg"}}}})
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

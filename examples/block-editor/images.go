package main

import (
	"context"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/url"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
	"github.com/egoist/mygo/ui/richtext"
)

// Decode on the file reader or picker goroutine. Limit both the input
// and the decoded dimensions before allocating a bitmap.
func decodePhoto(f *os.File) (ui.ImageSource, error) {
	defer f.Close()
	const limit = 24 << 20
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("unsupported image file")
	}
	cfg, format, err := image.DecodeConfig(f)
	if err != nil {
		return nil, err
	}
	if format != "jpeg" && format != "png" || cfg.Height <= 0 || cfg.Width <= 0 || cfg.Width > 24000000/cfg.Height {
		return nil, errors.New("unsupported image format or dimensions")
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(f, limit))
	if err != nil {
		return nil, err
	}
	return ui.DecodeBitmapScaled(data, 2048)
}

func pickPhoto(base string) mdeditor.ImagePicker {
	return func(ctx context.Context) (mdeditor.Image, error) {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Filters: []mygo.FileFilter{{Name: "PNG / JPEG", Extensions: []string{"png", "jpg", "jpeg"}}}})
		if err != nil || len(paths) == 0 {
			return mdeditor.Image{}, err
		}
		if err := ctx.Err(); err != nil {
			return mdeditor.Image{}, err
		}
		path := paths[0]
		f, err := os.Open(path)
		if err != nil {
			return mdeditor.Image{}, err
		}
		src, err := decodePhoto(f)
		if err != nil {
			return mdeditor.Image{}, err
		}
		if rel, err := filepath.Rel(base, path); base != "" && err == nil && filepath.IsLocal(rel) {
			path = rel
		}
		return mdeditor.Image{Name: filepath.Base(path), URL: (&url.URL{Path: filepath.ToSlash(path)}).String(), Source: src}, nil
	}
}

// Only resolve relative paths beneath the opened document. Keep missing
// images and external references in the Markdown without fetching them.
func loadPhotos(dir, source string) *richtext.Text {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil
	}
	defer root.Close()
	t := mdeditor.NewDocument(source).Text()
	cache := map[string]ui.ImageSource{}
	for at, run := range t.Runs(0, t.Len()) {
		a := run.Attributes.Attachment
		if a == nil || a.Kind != richtext.ImageObject {
			continue
		}
		u, err := url.Parse(a.URL)
		if err != nil || u.Scheme != "" || u.Host != "" {
			continue
		}
		name := filepath.FromSlash(u.Path)
		if !filepath.IsLocal(name) {
			continue
		}
		src, ok := cache[name]
		if !ok {
			if len(cache) >= 8 {
				continue
			}
			info, err := root.Stat(name)
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			f, err := root.Open(name)
			if err != nil {
				continue
			}
			src, err = decodePhoto(f)
			if err != nil {
				continue
			}
			cache[name] = src
		}
		clone := *a
		clone.Image = src
		attrs := run.Attributes
		attrs.Attachment = &clone
		t = t.ReplaceString(at, at+len([]rune(run.Text)), run.Text, attrs)
	}
	return &t
}

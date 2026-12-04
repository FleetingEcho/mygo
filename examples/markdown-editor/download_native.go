//go:build !js

package main

import (
	"errors"
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui/mdeditor"
)

func (a *app) downloadMarkdown(markdown string) {
	go func() {
		if err := saveMarkdown(markdown); err != nil {
			log.Printf("Download Markdown: %v", err)
		}
	}()
}

func saveMarkdown(markdown string) error {
	file, err := os.CreateTemp("", "mygo-markdown-*.md")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.WriteString(markdown)
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	_, err = mygo.Dialog.SaveCopy(file.Name(), "document.md")
	return err
}

// downloadImage has the user save a copy of an image of the document, off the
// UI thread: its bytes come from its file or address, and the native save
// panel asks where they go, with the extension kept.
func (a *app) downloadImage(img mdeditor.Image) {
	base := a.folderOf(a.preset)
	var fetch func(string) ([]byte, error)
	if read := a.images.fetch; read != nil {
		fetch = func(url string) ([]byte, error) { return read(base, url) }
	}
	go func() {
		if err := saveImageCopy(base, fetch, img); err != nil {
			log.Printf("Download image: %v", err)
		}
	}()
}

func saveImageCopy(base string, fetch func(string) ([]byte, error), img mdeditor.Image) error {
	data, err := imageBytes(base, fetch, img.URL)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "mygo-image-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	name := downloadName(img, data)
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	_, err = mygo.Dialog.SaveCopy(path, name)
	return err
}

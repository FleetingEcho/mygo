//go:build !js

package main

import (
	"errors"
	"log"
	"os"

	"github.com/egoist/mygo"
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

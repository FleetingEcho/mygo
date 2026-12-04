//go:build !js

package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui/mdeditor"
)

// maxMarkdownBytes bounds a dropped file: more is hardly a document.
const maxMarkdownBytes = 8 << 20

// openedFile is a Markdown file read off the UI thread, for the editor of
// preset.
type openedFile struct {
	preset  int
	path    string
	doc     *mdeditor.Document
	binding *mdeditor.Binding
	err     error
	kept    bool // the user kept what the editor shows
}

func (a *app) openMarkdownOption() func(string) { return a.openMarkdown }

// dropMarkdown opens the first Markdown file of those dropped.
func (a *app) dropMarkdown(files []string) {
	for _, file := range files {
		switch strings.ToLower(filepath.Ext(file)) {
		case ".md", ".markdown", ".mdown", ".mkd", ".mdx":
			a.openMarkdown(file)
			return
		}
	}
}

// openMarkdown reads the file at path off the UI thread, asks whether it may
// replace what the editor in front shows, and shows it there. The demo saves
// nothing: the file is only read. Files dropped while one is being opened are
// left.
func (a *app) openMarkdown(path string) {
	if a.opening {
		return
	}
	a.opening = true
	preset, opened, services, confirm, locale := a.preset, a.opened, a.services, a.confirm, a.locale
	go func() {
		result := openedFile{preset: preset, path: path}
		result.doc, result.binding, result.err = readMarkdown(path)
		// A file that cannot be read is not asked about.
		if result.err == nil && confirm != nil {
			var replace bool
			replace, result.err = confirm(replaceQuestion(locale, preset, path))
			result.kept = !replace
		}
		opened <- result
		services.Invalidate()
	}()
}

// replaceQuestion asks, in the language of the app, whether the file may take
// the place of what the editor of preset shows. Enter and Escape keep it.
func replaceQuestion(locale string, preset int, path string) mygo.MessageOptions {
	name, tab := filepath.Base(path), [...]string{"Simple", "Notion"}[preset]
	title := fmt.Sprintf("Open “%s”?", name)
	detail := fmt.Sprintf("It replaces the document in the %s tab. Changes you have not downloaded are lost.", tab)
	buttons := []string{"Replace", "Cancel"}
	if chinese(locale) {
		title = fmt.Sprintf("打开“%s”？", name)
		detail = fmt.Sprintf("它会替换 %s 页签中的文档，尚未下载的修改会丢失。", tab)
		buttons = []string{"替换", "取消"}
	}
	return mygo.MessageOptions{
		Type: mygo.MessageWarning, Message: title, Detail: detail, Buttons: buttons,
		DefaultButton: 1, CancelButton: 1, DestructiveButtons: []int{0},
	}
}

// askToReplace shows the question on the window. Call it off the UI thread.
func (a *app) askToReplace(question mygo.MessageOptions) (bool, error) {
	question.Parent = a.win
	answer, err := mygo.Dialog.Message(question)
	return err == nil && answer.Button == 0, err
}

func readMarkdown(path string) (*mdeditor.Document, *mdeditor.Binding, error) {
	// Check before opening: opening a pipe would wait for its writer.
	if info, err := os.Stat(path); err != nil {
		return nil, nil, err
	} else if !info.Mode().IsRegular() {
		return nil, nil, errors.New("not a file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxMarkdownBytes+1))
	switch {
	case err != nil:
		return nil, nil, err
	case len(data) > maxMarkdownBytes:
		return nil, nil, errors.New("larger than 8 MB")
	case !utf8.Valid(data):
		return nil, nil, errors.New("not UTF-8 text")
	}
	newDocument := mdeditor.NewDocument
	if strings.EqualFold(filepath.Ext(path), ".mdx") {
		newDocument = mdeditor.NewMDXDocument
	}
	doc := newDocument(strings.TrimPrefix(string(data), "\ufeff"))
	binding, err := mdeditor.NewBinding(doc)
	if err != nil {
		return nil, nil, fmt.Errorf("bind the document: %w", err)
	}
	doc.SetSelection(0, 0)
	return doc, binding, nil
}

// takeOpened shows the files that have been read.
func (a *app) takeOpened() {
	for {
		select {
		case file := <-a.opened:
			a.opening = false
			if file.err != nil {
				log.Printf("Open %s: %v", file.path, file.err)
				continue
			}
			if file.kept {
				continue
			}
			old := a.docs[file.preset]
			delete(a.images.folders, old)
			delete(a.images.scanned, old)
			a.docs[file.preset], a.bindings[file.preset] = file.doc, file.binding
			a.files[file.preset] = file.path
			a.settingsOf[file.preset] = ""
			a.images.folders[file.doc] = filepath.Dir(file.path)
			withDemoImage(file.doc, a.images)
		default:
			return
		}
	}
}

package main

import "github.com/egoist/mygo"

// A browser has no files to open by their paths.
type openedFile struct{}

func (a *app) openMarkdownOption() func(string) { return nil }

func (a *app) dropMarkdown([]string) {}

func (a *app) takeOpened() {}

func (a *app) askToReplace(mygo.MessageOptions) (bool, error) { return false, nil }

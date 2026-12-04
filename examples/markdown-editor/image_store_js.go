package main

import "github.com/egoist/mygo/ui/mdeditor"

// A browser has no folders to copy into: dropped files are not taken.
func documentFolder() string { return "" }

func storeImages(string) mdeditor.ImageStore { return nil }

func (a *app) fileOptions() (mdeditor.FileStore, func(string)) { return nil, nil }

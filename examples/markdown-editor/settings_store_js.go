package main

import "github.com/egoist/mygo/ui/mdeditor"

// A browser has no project folder to keep settings in.
func loadImageSettings(string) (mdeditor.ImageSettings, bool, error) {
	return mdeditor.ImageSettings{}, false, nil
}

func saveImageSettings(string, mdeditor.ImageSettings) error { return nil }

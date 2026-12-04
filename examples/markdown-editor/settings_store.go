//go:build !js

package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui/mdeditor"
)

// settingsFile keeps a project's settings, in the project's folder: each
// project has its own, which moves with it.
const settingsFile = ".markdown-editor.json"

type projectSettings struct {
	Images mdeditor.ImageSettings `json:"images"`
}

// loadImageSettings reads the settings of the project in folder: false when it
// has none.
func loadImageSettings(project string) (mdeditor.ImageSettings, bool, error) {
	var settings projectSettings
	if project == "" {
		return settings.Images, false, nil
	}
	data, err := os.ReadFile(filepath.Join(project, settingsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return settings.Images, false, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &settings)
	}
	if err != nil {
		return mdeditor.ImageSettings{}, false, err
	}
	if f := settings.Images.Folder; f != "" && !filepath.IsAbs(f) {
		settings.Images.Folder = filepath.Join(project, filepath.FromSlash(f))
	}
	return settings.Images, true, nil
}

// saveImageSettings writes them. A folder inside the project is kept relative
// to it, so that the file means the same wherever the project is. The file is
// replaced whole: a crash leaves the old one.
func saveImageSettings(project string, images mdeditor.ImageSettings) (err error) {
	if project == "" {
		return nil
	}
	if filepath.IsAbs(images.Folder) {
		if rel, err := filepath.Rel(project, images.Folder); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			images.Folder = filepath.ToSlash(rel)
		}
	}
	data, err := json.MarshalIndent(projectSettings{Images: images}, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(project, settingsFile+".*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(file.Name())
		}
	}()
	_, err = file.Write(append(data, '\n'))
	if err = errors.Join(err, file.Chmod(0o644), file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(project, settingsFile))
}

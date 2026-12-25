package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui/mdeditor"
)

// maxPlaces is how many documents the app remembers where the user was in.
const maxPlaces = 200

// place is where the user was in the document at Path.
type place struct {
	Path     string            `json:"path"`
	Position mdeditor.Position `json:"position"`
}

var placesMu sync.Mutex

// readPlaces returns the documents' places, the last first. A list that cannot
// be read is an empty one: it is only a convenience.
func readPlaces() (places []place) {
	if data, err := os.ReadFile(dataPath("positions.json")); err == nil && json.Unmarshal(data, &places) != nil {
		return nil
	}
	return places
}

func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	return a == b || runtime.GOOS == "windows" && strings.EqualFold(a, b)
}

func placeIn(path string) (mdeditor.Position, bool) {
	placesMu.Lock()
	defer placesMu.Unlock()
	for _, p := range readPlaces() {
		if samePath(p.Path, path) {
			return p.Position, true
		}
	}
	return mdeditor.Position{}, false
}

func keepPlace(path string, at mdeditor.Position) error {
	placesMu.Lock()
	defer placesMu.Unlock()
	was := readPlaces()
	if len(was) > 0 && samePath(was[0].Path, path) && was[0].Position == at {
		return nil
	}
	places := append([]place{{path, at}}, slices.DeleteFunc(was, func(p place) bool { return samePath(p.Path, path) })...)
	return writeJSON(dataPath("positions.json"), places[:min(len(places), maxPlaces)])
}

// keepPlace remembers where the user is in a saved document.
func (h *home) keepPlace() error {
	h.mu.Lock()
	path := h.path
	h.mu.Unlock()
	if path == "" {
		return nil
	}
	if at, ok := h.view.Position(); ok {
		return keepPlace(path, at)
	}
	return nil
}

// restorePlace goes where the user was: before the document was read again, or
// as it was last closed.
func (h *home) restorePlace() {
	if h.position != nil {
		h.view.SetPosition(*h.position)
		h.position = nil
	} else if h.path != "" {
		if at, ok := placeIn(h.path); ok {
			h.view.SetPosition(at)
		}
	}
}

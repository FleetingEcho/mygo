package main

import (
	"errors"
	"log"
	"sync"

	"github.com/egoist/mygo/plugins/spellcheck"
	"github.com/egoist/mygo/ui/mdeditor"
)

// spelling is the system's checker, which all windows share: nil where there is
// none, and then the editor has no setting for it.
var spelling mdeditor.Spelling

// openSpelling opens it before the first window.
var openSpelling = sync.OnceFunc(func() {
	checker, err := spellcheck.New()
	if err == nil {
		spelling = checker
	} else if !errors.Is(err, errors.ErrUnsupported) {
		log.Print(err)
	}
})

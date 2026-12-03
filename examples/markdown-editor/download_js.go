package main

import (
	"syscall/js"
	"time"

	"github.com/egoist/mygo/ui/mdeditor"
)

func (a *app) downloadMarkdown(markdown string) {
	window := js.Global()
	blob := window.Get("Blob").New([]any{markdown}, map[string]any{"type": "text/markdown;charset=utf-8"})
	urls := window.Get("URL")
	url := urls.Call("createObjectURL", blob).String()
	document := window.Get("document")
	link := document.Call("createElement", "a")
	link.Set("href", url)
	link.Set("download", "document.md")
	link.Get("style").Set("display", "none")
	document.Get("body").Call("appendChild", link)
	link.Call("click")
	link.Call("remove")
	time.AfterFunc(time.Second, func() { urls.Call("revokeObjectURL", url) })
}

// downloadImage saves an image through the browser: a link to its address
// that downloads. An image with no address has nothing to save.
func (a *app) downloadImage(img mdeditor.Image) {
	if img.URL == "" {
		return
	}
	document := js.Global().Get("document")
	link := document.Call("createElement", "a")
	link.Set("href", img.URL)
	link.Set("download", img.Name)
	link.Get("style").Set("display", "none")
	document.Get("body").Call("appendChild", link)
	link.Call("click")
	link.Call("remove")
}

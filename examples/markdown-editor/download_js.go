package main

import (
	"syscall/js"
	"time"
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

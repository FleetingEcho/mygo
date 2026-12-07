package mdeditor

import "github.com/egoist/mygo/legacy/ui"

// sourceResult is a source built off the UI thread.
type sourceResult struct {
	generation int
	version    uint64 // the document's version it was built from
	binding    *Binding
	editor     *sourceEditor
	err        error
}

// inSource reports whether the source is shown, or being built to be.
func (state *editorState) inSource() bool { return state.source != nil || state.sourceLoading }

// toggleSource shows the Markdown source in the editor's place, or returns to
// the editor. The source is built from the document as it is now, off the UI
// thread, as a large document takes seconds to write as Markdown and parse:
// the editor gives way to a note at once, and the source takes its place when
// it is ready. Leaving while it is built drops it. What is typed in the source
// reaches the document every frame, so there is nothing to apply when it ends.
// A document the source cannot be built from stays in the editor.
func toggleSource(doc *Document, state *editorState) {
	if state.inSource() || !state.sourceEnabled {
		state.source, state.sourceEditor, state.sourceLoading = nil, nil, false
		state.sourceGeneration++
		return
	}
	startSource(doc, state)
}

func startSource(doc *Document, state *editorState) {
	state.sourceLoading = true
	state.sourceGeneration++
	generation, version := state.sourceGeneration, doc.Rich().Version()
	if state.sourceResults == nil {
		state.sourceResults = make(chan sourceResult, 1)
	}
	results, services := state.sourceResults, state.services
	// The editor is not built while the source is, so nothing edits the
	// document meanwhile; a version that moved anyway is caught on arrival.
	go func() {
		result := sourceResult{generation: generation, version: version}
		result.binding, result.err = NewBinding(doc)
		if result.err == nil {
			result.editor = newSourceEditor(result.binding)
		}
		results <- result
		services.Invalidate()
	}()
}

// drainSourceResult takes a finished source into the editor, unless the editor
// was left meanwhile. A document that changed while it was built, which only
// the app can do, has it built again.
func drainSourceResult(doc *Document, state *editorState) {
	for {
		select {
		case result := <-state.sourceResults:
			if result.generation != state.sourceGeneration || !state.sourceLoading {
				continue
			}
			state.sourceLoading = false
			switch {
			case result.err != nil:
				state.report(result.err)
			case result.version != doc.Rich().Version():
				startSource(doc, state)
			default:
				state.source, state.sourceEditor, state.sourceFresh = result.binding, result.editor, true
			}
		default:
			return
		}
	}
}

// buildSourceLoading is what the editor shows while the source is built.
func buildSourceLoading(c *ui.Context, state *editorState) ui.Element {
	return ui.Column(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		ui.Text(c, state.m().PreparingSource).TextColor(c.Theme().TextMuted)
	})
}

// buildSourceMode builds the Markdown source in the code editor, with its
// minimap, and takes its input into the document. It returns the editor's
// element, which View reports as its own: Changed is true for what is typed.
func buildSourceMode(c *ui.Context, state *editorState, opts Options) ui.Element {
	text := state.sourceEditor.build(c, state.m().RawMarkdown, state.sourceFresh)
	state.sourceFresh = false
	if err := state.source.syncRaw(); err != nil {
		// The document and its source no longer agree: leave the source, and say so.
		state.report(err)
		state.source, state.sourceEditor = nil, nil
		state.services.Invalidate()
	}
	return text
}

package mdeditor

import (
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// inSource reports whether the source is shown, or being built to be.
func (state *editorState) inSource() bool { return state.source != nil || state.sourceLoading }

// toggleSource shows the Markdown source in the editor's place, or returns to
// the editor. The source is built from the document as it is now, which takes
// a while for a large one: the editor gives way to a note at once, and the
// source takes its place after the note showed. Leaving meanwhile drops it.
// What is typed in the source reaches the document with each frame, so there
// is nothing to apply when it ends. A document the source cannot be built from
// stays in the editor.
func toggleSource(doc *Document, state *editorState) {
	defer state.invalidate()
	if state.inSource() || !state.sourceEnabled {
		if !state.syncSource() {
			return
		}
		state.source, state.sourceEditor, state.sourceLoading = nil, nil, false
		state.sourceGeneration++
		return
	}
	startSource(doc, state)
}

// sourceDelay lets the note of a source being built show before it is.
const sourceDelay = 20 * time.Millisecond

func startSource(doc *Document, state *editorState) {
	state.sourceLoading = true
	state.sourceGeneration++
	generation := state.sourceGeneration
	closeSlash(state)
	closeEmoji(state)
	state.c.After(sourceDelay, func() {
		if generation != state.sourceGeneration || !state.sourceLoading {
			return
		}
		state.sourceLoading = false
		defer state.invalidate()
		binding := state.opts.Binding
		var err error
		if binding == nil {
			binding, err = NewBinding(doc)
		} else {
			_, err = binding.Snapshot()
		}
		if err != nil {
			state.report(err)
			return
		}
		state.source, state.sourceEditor = binding, newSourceEditor(binding)
	})
}

// buildSourceLoading is what the editor shows while the source is built.
func buildSourceLoading(state *editorState) {
	ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
		ui.Text(state.m().PreparingSource).Style(style.TextColor(style.Palette.TextMuted))
	})
}

// buildSourceMode builds the Markdown source in the code editor, and takes
// its input into the document.
func buildSourceMode(state *editorState) {
	source := state.sourceEditor
	if source == nil {
		return
	}
	source.build(state.m().RawMarkdown)
	ui.AfterFrame(func() {
		if state.sourceEditor != source {
			return
		}
		state.syncSource()
	})
}

// Keep the source open on failure so the user can recover their edits.
// A change of spelling alone (e.g. * to -) need not change the rich version.
func (state *editorState) syncSource() bool {
	if state.sourceEditor == nil {
		return true
	}
	before := state.source.Buffer().Version()
	state.sourceEditor.mirror()
	change, err := state.source.source.Sync()
	if err != nil {
		state.report(err)
		return false
	}
	if !change.RichChanged && before != state.source.Buffer().Version() {
		state.sourceChanged = true
		if state.opts.OnChange != nil {
			state.opts.OnChange()
		}
	}
	return true
}

func (state *editorState) withMarkdown(use func(string)) {
	if !state.syncSource() {
		return
	}
	binding := state.source
	if binding == nil {
		binding = state.opts.Binding
	}
	if binding == nil {
		use(state.doc.Markdown())
		return
	}
	snapshot, err := binding.Snapshot()
	if err != nil {
		state.report(err)
		return
	}
	use(snapshot.String())
}

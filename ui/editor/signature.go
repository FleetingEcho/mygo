package editor

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// SignatureHelpRequest asks for the signature of the call whose
// arguments the caret is in, as the text typed asks.
type SignatureHelpRequest struct {
	Offset  int
	Version uint64
}

// signature is the card showing the signature of the call the caret is
// in.
type signature struct {
	shown bool
	// start and end are the call's range, which the caret stays in while
	// the card shows.
	start, end int
	text       string
	build      func()
	gen        int // counts the signatures shown
}

func (s *signature) close() { s.shown, s.build, s.text = false, nil, "" }

// followSignature takes the card away when the caret left its call.
func (ed *editor) followSignature() {
	if s := &ed.sig; s.shown {
		if off := ed.primary().head; off < s.start || off > s.end {
			s.close()
		}
	}
}

// requestSignature asks the app for the signature of the call the newest
// caret is in.
func (ed *editor) requestSignature() {
	if ed.o.onSignatureHelp != nil {
		ed.o.onSignatureHelp(SignatureHelpRequest{Offset: ed.primary().head, Version: ed.view.version})
	}
}

// ShowSignatureHelp shows the signature of the call whose arguments the
// caret is in: a card pointing at the range start to end, with text in
// the editor's font and what build adds, as a language server's. It goes
// on Escape, or when the caret leaves the range.
func (st *State) ShowSignatureHelp(start, end int, text string, build func()) {
	st.ensure()
	st.ed.sync()
	s := &st.ed.sig
	s.shown, s.start, s.end, s.text, s.build = true, start, end, text, build
	s.gen++
	st.ed.update()
}

// SignatureCard is the signature of the call the caret is in, as
// RenderSignature builds it.
type SignatureCard struct {
	c  *ui.Context
	ed *editor
}

// Anchor is the element the card points at, a box where the call starts.
// A renderer can attach a card of its own to it.
func (s *SignatureCard) Anchor() ui.Element { return s.ed.parts.sigAnchor }

// Text is the text ShowSignatureHelp gave, and Content makes what its
// function makes, when it gave one.
func (s *SignatureCard) Text() string { return s.ed.sig.text }

func (s *SignatureCard) Content() {
	if b := s.ed.sig.build; b != nil {
		b()
	}
}

// Range is the call's text, from start to end.
func (s *SignatureCard) Range() (start, end int) { return s.ed.sig.start, s.ed.sig.end }

// Font is the editor's font, and Theme its colors.
func (s *SignatureCard) Font() Font    { return s.ed.view.font }
func (s *SignatureCard) Theme() *Theme { return s.ed.theme }

// DefaultSignature fills panel with the editor's own signature card: the
// text in the editor's font and what the app makes, all of it
// selectable.
func DefaultSignature(panel ui.Element, s *SignatureCard) {
	panel.Style(style.Padding(6, 8), style.MaxWidth(600))
	if text := s.Text(); text != "" {
		font := s.Font()
		ui.Text(text).Style(style.Font(font.Family), style.FontSize(font.Size), style.TextColor(s.Theme().Text)).Selectable()
	}
	s.Content()
}

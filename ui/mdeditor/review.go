package mdeditor

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

type reviewModel struct {
	changes     []Change
	byParagraph map[string]Change
	space       map[int]float32
}

func newReviewModel(doc *Document, changes []Change) *reviewModel {
	m := &reviewModel{changes: changes, byParagraph: make(map[string]Change), space: make(map[int]float32)}
	for _, change := range changes {
		m.byParagraph[change.ParagraphID] = change
	}
	if len(changes) > 0 {
		index := 0
		for _, paragraph := range doc.Text().Paragraphs() {
			change, ok := m.byParagraph[paragraph.Style.ID]
			if !ok {
				index++
				continue
			}
			m.space[index+1] = reviewHeight(change, 60)
			index++
		}
	}
	return m
}

func reviewHeight(change Change, width int) float32 {
	if change.NewMarkdown == "" {
		return 42
	}
	lines := max(1, (len([]rune(richtext.ParseMarkdown(change.NewMarkdown).PlainText()))+width-1)/width)
	height := float32(32 + lines*24)
	if change.Conflict {
		height += 20
	}
	return height
}

func (m *reviewModel) locked(doc *Document) bool {
	if len(m.changes) == 0 {
		return false
	}
	anchor, caret := doc.Selection()
	if anchor > caret {
		anchor, caret = caret, anchor
	}
	for _, change := range m.changes {
		if change.Conflict {
			continue
		}
		location, ok := findParagraph(doc.Text(), change.ParagraphID)
		if ok && anchor <= location.end && caret >= location.start {
			return true
		}
	}
	return false
}

func (m *reviewModel) spans(paragraphID string, spans []ui.Span) []ui.Span {
	change, ok := m.byParagraph[paragraphID]
	if !ok {
		return spans
	}
	for i := range spans {
		if change.Conflict {
			spans[i].Background = ui.RGBA(202, 138, 4, 0.14)
			continue
		}
		spans[i].Color = ui.Color{R: 120, G: 35, B: 35, A: 255}
		spans[i].Background = ui.RGBA(220, 38, 38, 0.10)
		spans[i].Strikethrough = true
	}
	return spans
}

func reviewTextSpans(text richtext.Text) []ui.Span {
	var out []ui.Span
	for _, paragraph := range text.Paragraphs() {
		for _, run := range paragraph.Runs {
			a := run.Attributes
			span := ui.Span{Text: run.Text, Font: a.Font, Size: a.Size, Weight: a.Weight, Italic: a.Italic,
				Color: a.Color, Underline: a.Underline, Strikethrough: a.Strikethrough,
				Background: a.Background, BaselineShift: 0}
			if a.Code {
				span.Font = "monospace"
			}
			if a.Link != "" {
				span.Underline = true
			}
			out = append(out, span)
		}
		if paragraph.Style.Heading > 0 {
			for i := range out {
				out[i].Weight = 700
				if out[i].Size == 0 {
					out[i].Size = []float32{28, 24, 20, 18, 16, 15, 14}[paragraph.Style.Heading]
				}
			}
		}
		break // agent proposals are one paragraph by contract
	}
	return out
}

func buildReviewOverlays(c *ui.Context, doc *Document, state *editorState, text ui.Element, model *reviewModel, boxes []richtext.ParagraphBox) {
	if len(model.changes) == 0 {
		return
	}
	for _, change := range model.changes {
		location, ok := findParagraph(doc.Text(), change.ParagraphID)
		if !ok {
			continue
		}
		top := float32(-1)
		for _, box := range boxes {
			if box.Start == location.start {
				top = box.Top + box.Height + 3
				break
			}
		}
		if top < 0 {
			continue
		}
		change := change
		panel := ui.Column(c).Absolute().Left(0).Top(top).Width(text.Bounds().W).Padding(5, 8).Gap(3).
			Background(ui.RGBA(22, 163, 74, 0.10)).Role(ui.RoleInsertion).Label("Proposed change " + change.ChangeID)
		panel.Children(func() {
			if change.NewMarkdown == "" {
				ui.Text(c, "Delete this paragraph").TextColor(c.Theme().TextMuted)
			} else {
				ui.RichText(c, reviewTextSpans(richtext.ParseMarkdown(change.NewMarkdown))...).Width(max(20, text.Bounds().W-16))
			}
			if change.Conflict {
				ui.Text(c, "Conflict: this paragraph changed after the request").TextColor(c.Theme().TextMuted)
			}
			ui.Row(c).Gap(6).Justify(ui.End).Children(func() {
				if ui.Button(c, "Reject").KeepFocus().Label("Reject " + change.ChangeID).Clicked() {
					state.agentSession.Reject(change.ChangeID)
				}
				if ui.PrimaryButton(c, "Accept").KeepFocus().Label("Accept " + change.ChangeID).Disabled(change.Conflict).Clicked() {
					reportAgentError(state, state.agentSession.Accept(change.ChangeID))
				}
			})
		})
	}
	if state.reviewAnnounced != len(model.changes) {
		state.reviewAnnounced = len(model.changes)
		c.Announce(fmt.Sprintf("%d proposed change(s) to review", len(model.changes)))
	}
}

func reportAgentError(state *editorState, err error) {
	if err == nil || state.agentErr != nil && err.Error() == state.agentErr.Error() {
		return
	}
	state.agentErr = err
	if state.onError != nil {
		state.onError(err)
	}
}

func selectedChange(changes []Change, selected int) (Change, bool) {
	if len(changes) == 0 {
		return Change{}, false
	}
	selected = max(0, min(selected, len(changes)-1))
	return changes[selected], true
}

func scopeForSelection(doc *Document) []string {
	anchor, caret := doc.Selection()
	if anchor == caret {
		return nil // a caret means the whole document, not one empty scope
	}
	if anchor > caret {
		anchor, caret = caret, anchor
	}
	var scope []string
	for start, paragraph := range doc.Text().Paragraphs() {
		_, end := doc.Text().ParagraphRange(start)
		if start < caret && end >= anchor {
			scope = append(scope, paragraph.Style.ID)
		}
	}
	return scope
}

func changeSummary(change Change) string {
	text := strings.TrimSpace(richtext.ParseMarkdown(change.NewMarkdown).PlainText())
	if change.NewMarkdown == "" {
		return "Delete paragraph"
	}
	return text
}

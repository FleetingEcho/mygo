package mdeditor

import (
	"crypto/rand"
	"strings"

	"github.com/egoist/mygo/ui"
)

func configureAgent(c *ui.Context, doc *Document, state *editorState, opts Options) *AgentSession {
	if opts.Agent == nil {
		if state.agentSession != nil {
			state.agentSession.Cancel()
			state.agentSession = nil
		}
		return nil
	}
	// Replacing a backend in place would lose its session. Re-key the editor
	// when an app intentionally changes models mid-session.
	if state.agentSession == nil {
		state.agentSession = NewAgentSession(doc, opts.Agent, state.services)
	}
	state.agentSession.Drain()
	reportAgentError(state, state.agentSession.Err())
	changes := state.agentSession.Changes()
	if len(changes) == 0 {
		state.reviewAnnounced = 0
	}
	state.agentSelected = max(0, min(state.agentSelected, max(0, len(changes)-1)))
	return state.agentSession
}

func sendAgent(doc *Document, state *editorState, instruction string) bool {
	if state.agentSession == nil || state.agentSession.Running() {
		return false
	}
	doc.IdentifyParagraphs(rand.Text)
	scope := scopeForSelection(doc)
	state.reviewAnnounced = 0
	state.agentSelected = 0
	return state.agentSession.Ask(instruction, scope)
}

// AgentBar builds a standalone bottom prompt bar around an existing session.
// Apps may place it separately from Editor; Editor already adds it when
// Options.Agent is non-nil.
func AgentBar(c *ui.Context, doc *Document, session *AgentSession) ui.Element {
	if doc == nil || session == nil {
		panic("mdeditor: AgentBar requires a Document and AgentSession")
	}
	box := ui.Box(c)
	state := ui.Local(box, "mdeditor-agent", func() editorState { return editorState{agentSession: session} })
	state.agentSession = session
	session.Drain()
	box.Children(func() { agentBarContents(c, doc, state) })
	return box
}

func buildAgentBar(c *ui.Context, doc *Document, state *editorState) {
	ui.Column(c).Padding(6, 12).Gap(2).Children(func() { agentBarContents(c, doc, state) })
}

func agentBarContents(c *ui.Context, doc *Document, state *editorState) {
	session := state.agentSession
	changes := session.Changes()
	ui.Column(c).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
		panel := ui.Row(c).Width(540).MaxWidth(540).MinWidth(0).Padding(6).Gap(6).AlignItems(ui.Center).
			Border(1, c.Theme().Accent.Alpha(0.35)).Radius(14).Background(c.Theme().Surface).Busy(session.Running())
		panel.Children(func() {
			prompt := ui.TextArea(c, &state.agentPrompt).Label("AI prompt").Placeholder("Ask about this document or request a change…").
				Lines(1, 4).Grow(1).MinWidth(0).OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEnter && k.Mods == 0 {
					if session.Running() {
						session.Cancel()
						return true
					}
					if sendAgent(doc, state, k.Text()) {
						k.SetText("")
					}
					return true
				}
				// Shift-Enter inserts a newline. Escape deliberately does not
				// cancel a running public AI-page-compatible session.
				return false
			})
			if state.agentFocus {
				prompt.AutoFocus()
				state.agentFocus = false
			}
			if session.Running() {
				if ui.Button(c, "Stop").KeepFocus().Label("Stop").Clicked() {
					session.Cancel()
				}
			} else {
				if ui.PrimaryButton(c, "↑").KeepFocus().Label("Send").Disabled(strings.TrimSpace(state.agentPrompt) == "").Clicked() {
					if sendAgent(doc, state, state.agentPrompt) {
						state.agentPrompt = ""
					}
				}
			}
		})
		ui.Box(c).Width(44).Height(4).Radius(2).Background(c.Theme().Border)
	})
	if session.Err() != nil {
		ui.Text(c, session.Err().Error()).Role(ui.RoleStatus).TextColor(ui.RGB(190, 30, 45))
	}
	if len(changes) > 0 {
		ui.Row(c).Gap(5).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			if len(changes) > 1 {
				if ui.Button(c, "↑").KeepFocus().Label("Previous change").Disabled(state.agentSelected == 0).Clicked() {
					state.agentSelected--
					scrollToChange(doc, changes[state.agentSelected])
				}
				if ui.Button(c, "↓").KeepFocus().Label("Next change").Disabled(state.agentSelected >= len(changes)-1).Clicked() {
					state.agentSelected++
					scrollToChange(doc, changes[state.agentSelected])
				}
			}
			if change, ok := selectedChange(changes, state.agentSelected); ok {
				if ui.Button(c, "Reject").KeepFocus().Label("Reject current change").Clicked() {
					session.Reject(change.ChangeID)
				}
				if ui.PrimaryButton(c, "Accept").KeepFocus().Label("Accept current change").Disabled(change.Conflict).Clicked() {
					reportAgentError(state, session.Accept(change.ChangeID))
				}
			}
			if len(changes) > 1 {
				if ui.Button(c, "Reject all").KeepFocus().Clicked() {
					session.RejectAll()
				}
				if ui.Button(c, "Accept all").KeepFocus().Clicked() {
					reportAgentError(state, session.AcceptAll())
				}
			}
			if ui.Button(c, "Close suggestions").KeepFocus().Clicked() {
				session.RejectAll()
			}
		})
	}
}

func scrollToChange(doc *Document, change Change) {
	location, ok := findParagraph(doc.Text(), change.ParagraphID)
	if !ok {
		return
	}
	index := 0
	for start := range doc.Text().Paragraphs() {
		if start == location.start {
			doc.ScrollToParagraph(index, ui.ScrollCenter)
			return
		}
		index++
	}
}

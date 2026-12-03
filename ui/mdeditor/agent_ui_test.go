package mdeditor

import (
	"context"
	"crypto/rand"
	"testing"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/ui"
)

func startAgentUI(t *testing.T, doc *Document, agent *scriptedAgent, scope bool) (*ui.Tester, View) {
	t.Helper()
	if scope {
		_, end := doc.Text().ParagraphRange(0)
		doc.SetSelection(0, end)
	}
	var view View
	tt := ui.NewTester(func(c *ui.Context) {
		view = Editor(c, doc, Options{Preset: AgentPreset, Agent: agent})
	}, 1000, 700)
	return tt, view
}

func sendAgentPrompt(t *testing.T, tt *ui.Tester, agent *scriptedAgent, text string) *agentCall {
	t.Helper()
	if err := tt.Click("AI prompt"); err != nil {
		t.Fatal(err)
	}
	tt.Type(text)
	tt.Key(0, ui.KeyEnter)
	return wait.For(t, "agent request", agent.calls)
}

func deliverAgentProposal(t *testing.T, tt *ui.Tester, view *View, call *agentCall, proposal Proposal) {
	t.Helper()
	call.out <- proposal
	wait.Until(t, "agent review frame", func() bool {
		tt.Frame()
		return len(view.AgentSession().Changes()) > 0
	})
}

func TestScopeForSelectionSkipsFollowingParagraphStart(t *testing.T) {
	doc := NewDocument("One\n\nTwo")
	doc.IdentifyParagraphs(rand.Text)
	ids := testParagraphIDs(doc.Text())
	doc.SetSelection(0, 4) // "One\n": the newline, not the following paragraph
	if scope := scopeForSelection(doc); len(scope) != 1 || scope[0] != ids[0] {
		t.Fatalf("scope = %q, want only %q", scope, ids[0])
	}
}

func TestEditorAgentFlowAcceptAndUndo(t *testing.T) {
	doc := NewDocument("Original\n\nOther")
	agent := newScriptedAgent()
	tt, view := startAgentUI(t, doc, agent, true)
	call := sendAgentPrompt(t, tt, agent, "Rewrite the selection")
	ids := testParagraphIDs(doc.Text())
	if len(call.request.Scope) != 1 || call.request.Scope[0] != ids[0] {
		t.Fatalf("selection scope = %q, want %q", call.request.Scope, ids[0])
	}
	original := doc.Markdown()
	deliverAgentProposal(t, tt, &view, call, Proposal{ChangeID: "rewrite", ParagraphID: ids[0], NewMarkdown: "Improved **text**"})
	if got := doc.Markdown(); got != original {
		t.Fatalf("displayed proposal edited Markdown: %q", got)
	}
	if !tt.HasText("Improved") || !tt.HasText("Reject") || !tt.HasText("Accept") {
		t.Fatal("inline change review is not visible")
	}
	if err := tt.Click("Accept current change"); err != nil {
		t.Fatal(err)
	}
	if got := doc.Markdown(); got != "Improved **text**\n\nOther" {
		t.Fatalf("accepted Markdown = %q", got)
	}
	doc.Undo()
	if got := doc.Markdown(); got != original {
		t.Fatalf("accept Undo = %q, want %q", got, original)
	}
	finishCall(t, view.AgentSession(), call, nil)
}

func TestEditorAgentRejectLeavesText(t *testing.T) {
	doc := NewDocument("Original")
	agent := newScriptedAgent()
	tt, view := startAgentUI(t, doc, agent, false)
	call := sendAgentPrompt(t, tt, agent, "Rewrite")
	ids := testParagraphIDs(doc.Text())
	deliverAgentProposal(t, tt, &view, call, Proposal{ChangeID: "rewrite", ParagraphID: ids[0], NewMarkdown: "Replacement"})
	before := doc.Markdown()
	if err := tt.Click("Reject current change"); err != nil {
		t.Fatal(err)
	}
	if got := doc.Markdown(); got != before || doc.CanUndo() {
		t.Fatalf("Reject changed document: %q, undo %v", got, doc.CanUndo())
	}
	finishCall(t, view.AgentSession(), call, nil)
}

func TestEditorAgentStop(t *testing.T) {
	doc := NewDocument("Original")
	agent := newScriptedAgent()
	tt, view := startAgentUI(t, doc, agent, false)
	_ = view
	call := sendAgentPrompt(t, tt, agent, "Rewrite")
	if err := tt.Click("Stop"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-call.ctx.Done():
		if call.ctx.Err() != context.Canceled {
			t.Fatalf("Stop error = %v", call.ctx.Err())
		}
	default:
		t.Fatal("Stop did not cancel the backend context")
	}
	if got := doc.Markdown(); got != "Original" || doc.CanUndo() {
		t.Fatalf("Stop touched document: %q, undo %v", got, doc.CanUndo())
	}
	call.finish <- context.Canceled
}

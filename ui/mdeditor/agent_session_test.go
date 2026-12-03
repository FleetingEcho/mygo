package mdeditor

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// scriptedAgent hands each Edit call to its test. The test controls both the
// proposal stream and the return, without relying on scheduler timing.
type scriptedAgent struct {
	calls chan *agentCall
}

type agentCall struct {
	ctx      context.Context
	request  Request
	out      chan<- Proposal
	finish   chan error
	returned chan struct{}
}

func newScriptedAgent() *scriptedAgent {
	return &scriptedAgent{calls: make(chan *agentCall, 4)}
}

func (a *scriptedAgent) Edit(ctx context.Context, request Request, out chan<- Proposal) error {
	call := &agentCall{
		ctx:      ctx,
		request:  request,
		out:      out,
		finish:   make(chan error, 1),
		returned: make(chan struct{}),
	}
	a.calls <- call
	err := <-call.finish
	close(call.returned)
	return err
}

func startSession(t *testing.T, agent *scriptedAgent, doc *Document, instruction string, scope []string) (*AgentSession, *agentCall) {
	t.Helper()
	session := NewAgentSession(doc, agent, ui.Services{})
	if !session.Ask(instruction, scope) {
		t.Fatal("Ask rejected a new request")
	}
	call := wait.For(t, "agent Edit call", agent.calls)
	return session, call
}

func deliverProposal(t *testing.T, session *AgentSession, call *agentCall, proposal Proposal, count int) {
	t.Helper()
	call.out <- proposal
	wait.Until(t, "proposal delivery", func() bool {
		session.Drain()
		return len(session.Changes()) == count
	})
}

func finishCall(t *testing.T, session *AgentSession, call *agentCall, err error) {
	t.Helper()
	call.finish <- err
	wait.Until(t, "agent completion", func() bool {
		session.Drain()
		return session.Done()
	})
}

func testParagraphIDs(text richtext.Text) []string {
	var ids []string
	for _, paragraph := range text.Paragraphs() {
		ids = append(ids, paragraph.Style.ID)
	}
	return ids
}

func testParagraphs(text richtext.Text) []richtext.Paragraph {
	var paragraphs []richtext.Paragraph
	for _, paragraph := range text.Paragraphs() {
		paragraphs = append(paragraphs, paragraph)
	}
	return paragraphs
}

func testFindParagraph(text richtext.Text, id string) (int, int, richtext.Paragraph, bool) {
	for start, paragraph := range text.Paragraphs() {
		if paragraph.Style.ID == id {
			_, end := text.ParagraphRange(start)
			return start, end, paragraph, true
		}
	}
	return 0, 0, richtext.Paragraph{}, false
}

func replaceParagraphForTest(doc *Document, id, replacement string) {
	doc.Edit(func(edit *richtext.Edit) {
		start, end, _, ok := testFindParagraph(edit.Text(), id)
		if !ok {
			panic("test paragraph disappeared")
		}
		edit.ReplaceString(start, end, replacement, richtext.Attributes{})
	})
}

func TestAgentSessionProposalDoesNotEditBeforeAccept(t *testing.T) {
	doc := NewDocument("# Title\n\nBody")
	const original = "# Title\n\nBody"
	agent := newScriptedAgent()
	session, call := startSession(t, agent, doc, "  improve the body  ", nil)
	before := testParagraphs(doc.Text())
	ids := testParagraphIDs(doc.Text())
	if got, want := call.request.Instruction, "improve the body"; got != want {
		t.Fatalf("Instruction = %q, want %q", got, want)
	}
	if got := call.request.Markdown; got != original {
		t.Fatalf("request Markdown = %q, want %q", got, original)
	}
	if !reflect.DeepEqual(call.request.Scope, ids) {
		t.Fatalf("nil scope became %q, want all IDs %q", call.request.Scope, ids)
	}
	if len(call.request.Paragraphs) != 2 || call.request.Paragraphs[1].ID != ids[1] || call.request.Paragraphs[1].Markdown != "Body" {
		t.Fatalf("paragraph mapping = %#v", call.request.Paragraphs)
	}

	deliverProposal(t, session, call, Proposal{
		ChangeID: "body", ParagraphID: ids[1], NewMarkdown: "## Replacement **text**",
	}, 1)
	if got := doc.Markdown(); got != original {
		t.Fatalf("proposal changed Markdown to %q", got)
	}
	if doc.CanUndo() {
		t.Fatal("proposal added undo history")
	}
	changes := session.Changes()
	if got, want := changes[0].OriginalMarkdown, "Body"; got != want {
		t.Fatalf("OriginalMarkdown = %q, want %q", got, want)
	}
	if changes[0].Conflict {
		t.Fatal("unchanged proposal is in conflict")
	}

	if err := session.Accept("body"); err != nil {
		t.Fatal(err)
	}
	if got, want := doc.Markdown(), "# Title\n\n## Replacement **text**"; got != want {
		t.Fatalf("accepted Markdown = %q, want %q", got, want)
	}
	after := testParagraphs(doc.Text())
	if !reflect.DeepEqual(after[0], before[0]) {
		t.Fatalf("accept replaced the unrelated paragraph:\nbefore: %#v\nafter:  %#v", before[0], after[0])
	}
	if after[1].Style.ID != ids[1] || after[1].Style.Heading != 2 {
		t.Fatalf("accepted paragraph style = %+v, want ID %q heading 2", after[1].Style, ids[1])
	}
	bold := false
	for _, run := range after[1].Runs {
		if run.Text == "text" && run.Attributes.Weight == 700 {
			bold = true
		}
	}
	if !bold {
		t.Fatalf("accepted runs lost their Markdown attributes: %#v", after[1].Runs)
	}
	if len(session.Changes()) != 0 {
		t.Fatal("accepted change remained pending")
	}

	doc.Undo()
	if got := doc.Markdown(); got != original {
		t.Fatalf("Undo = %q, want %q", got, original)
	}
	if got := testParagraphIDs(doc.Text()); !reflect.DeepEqual(got, ids) {
		t.Fatalf("Undo IDs = %q, want %q", got, ids)
	}
	finishCall(t, session, call, nil)
	if session.Running() {
		t.Fatal("completion left session running")
	}
}

func TestAgentSessionOutsideEditConflictAndRejectUndo(t *testing.T) {
	doc := NewDocument("One\n\nTwo\n\nThree")
	const original = "One\n\nTwo\n\nThree"
	agent := newScriptedAgent()
	session, call := startSession(t, agent, doc, "revise", nil)
	ids := testParagraphIDs(doc.Text())
	deliverProposal(t, session, call, Proposal{ChangeID: "one", ParagraphID: ids[0], NewMarkdown: "First"}, 1)
	deliverProposal(t, session, call, Proposal{ChangeID: "two", ParagraphID: ids[1], NewMarkdown: "Second"}, 2)

	replaceParagraphForTest(doc, ids[2], "Outside")
	replaceParagraphForTest(doc, ids[1], "User edit")
	if err := session.Accept("one"); err != nil {
		t.Fatalf("outside-paragraph edits blocked accept: %v", err)
	}
	if got, want := doc.Markdown(), "First\n\nUser edit\n\nOutside"; got != want {
		t.Fatalf("Markdown after accept = %q, want %q", got, want)
	}
	beforeConflict := doc.Text()
	if err := session.Accept("two"); err == nil {
		t.Fatal("target-paragraph edit was overwritten")
	}
	if !doc.Text().Same(beforeConflict) {
		t.Fatal("conflicting accept changed the document")
	}
	changes := session.Changes()
	if len(changes) != 1 || changes[0].ChangeID != "two" || !changes[0].Conflict {
		t.Fatalf("conflicting review = %#v", changes)
	}
	if !session.Reject("two") {
		t.Fatal("Reject did not remove the conflict")
	}
	if session.Reject("two") {
		t.Fatal("Reject removed an unknown change twice")
	}

	doc.Undo()
	if got, want := doc.Markdown(), "One\n\nUser edit\n\nOutside"; got != want {
		t.Fatalf("first Undo = %q, want only accepted change undone %q", got, want)
	}
	doc.Undo()
	if got, want := doc.Markdown(), "One\n\nTwo\n\nOutside"; got != want {
		t.Fatalf("second Undo = %q, want target edit next %q", got, want)
	}
	doc.Undo()
	if got := doc.Markdown(); got != original {
		t.Fatalf("third Undo = %q, want %q", got, original)
	}
	if doc.CanUndo() {
		t.Fatal("Reject or conflict added an undo step")
	}
	finishCall(t, session, call, nil)
}

func TestAgentSessionAcceptAllIsOneUndoStep(t *testing.T) {
	doc := NewDocument("One\n\nTwo\n\nThree")
	const original = "One\n\nTwo\n\nThree"
	agent := newScriptedAgent()
	session, call := startSession(t, agent, doc, "revise all", nil)
	ids := testParagraphIDs(doc.Text())
	deliverProposal(t, session, call, Proposal{ChangeID: "one", ParagraphID: ids[0], NewMarkdown: "First"}, 1)
	deliverProposal(t, session, call, Proposal{ChangeID: "two", ParagraphID: ids[1], NewMarkdown: "**Second**"}, 2)
	deliverProposal(t, session, call, Proposal{ChangeID: "three", ParagraphID: ids[2], NewMarkdown: "Third"}, 3)
	if err := session.AcceptAll(); err != nil {
		t.Fatal(err)
	}
	if got, want := doc.Markdown(), "First\n\n**Second**\n\nThird"; got != want {
		t.Fatalf("AcceptAll Markdown = %q, want %q", got, want)
	}
	if got := testParagraphIDs(doc.Text()); !reflect.DeepEqual(got, ids) {
		t.Fatalf("AcceptAll IDs = %q, want %q", got, ids)
	}
	if len(session.Changes()) != 0 {
		t.Fatal("AcceptAll left applied changes pending")
	}
	doc.Undo()
	if got := doc.Markdown(); got != original {
		t.Fatalf("one Undo after AcceptAll = %q, want %q", got, original)
	}
	doc.Redo()
	if got, want := doc.Markdown(), "First\n\n**Second**\n\nThird"; got != want {
		t.Fatalf("Redo after AcceptAll = %q, want %q", got, want)
	}
	finishCall(t, session, call, nil)
}

func TestAgentSessionAcceptAllLeavesConflicts(t *testing.T) {
	doc := NewDocument("One\n\nTwo\n\nThree")
	agent := newScriptedAgent()
	session, call := startSession(t, agent, doc, "revise all", nil)
	ids := testParagraphIDs(doc.Text())
	deliverProposal(t, session, call, Proposal{ChangeID: "one", ParagraphID: ids[0], NewMarkdown: "First"}, 1)
	deliverProposal(t, session, call, Proposal{ChangeID: "two", ParagraphID: ids[1], NewMarkdown: "Second"}, 2)
	replaceParagraphForTest(doc, ids[1], "User edit")
	before := doc.Markdown()
	if err := session.AcceptAll(); err == nil {
		t.Fatal("AcceptAll hid a conflict")
	}
	if got, want := doc.Markdown(), "First\n\nUser edit\n\nThree"; got != want {
		t.Fatalf("AcceptAll Markdown = %q, want %q", got, want)
	}
	changes := session.Changes()
	if len(changes) != 1 || changes[0].ChangeID != "two" || !changes[0].Conflict {
		t.Fatalf("AcceptAll pending = %#v, want one conflict", changes)
	}
	session.RejectAll()
	doc.Undo()
	if got := doc.Markdown(); got != before {
		t.Fatalf("Undo after AcceptAll = %q, want %q", got, before)
	}
	finishCall(t, session, call, nil)
}

func TestAgentSessionDeletionBoundaries(t *testing.T) {
	tests := []struct {
		name       string
		paragraphs []richtext.Paragraph
		target     string
		check      func(*testing.T, *Document, []richtext.Paragraph)
	}{
		{
			name: "first",
			paragraphs: []richtext.Paragraph{
				{Style: richtext.ParagraphStyle{ID: "target"}, Runs: []richtext.Run{{Text: "Delete"}}},
				{Style: richtext.ParagraphStyle{ID: "next", Heading: 2}, Runs: []richtext.Run{{Text: "Keep", Attributes: richtext.Attributes{Weight: 700}}}},
			},
			target: "target",
			check: func(t *testing.T, doc *Document, before []richtext.Paragraph) {
				got := testParagraphs(doc.Text())
				if len(got) != 1 || !reflect.DeepEqual(got[0], before[1]) {
					t.Fatalf("first deletion left %#v, want original next paragraph %#v", got, before[1])
				}
			},
		},
		{
			name: "last after empty paragraph",
			paragraphs: []richtext.Paragraph{
				{Style: richtext.ParagraphStyle{ID: "first"}, Runs: []richtext.Run{{Text: "Keep"}}},
				{Style: richtext.ParagraphStyle{ID: "previous", Heading: 2}},
				{Style: richtext.ParagraphStyle{ID: "target"}, Runs: []richtext.Run{{Text: "Delete"}}},
			},
			target: "target",
			check: func(t *testing.T, doc *Document, before []richtext.Paragraph) {
				got := testParagraphs(doc.Text())
				want := before[:2]
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("last deletion left %#v, want %#v", got, want)
				}
			},
		},
		{
			name: "only",
			paragraphs: []richtext.Paragraph{
				{Style: richtext.ParagraphStyle{ID: "target", Heading: 1}, Runs: []richtext.Run{{Text: "Delete"}}},
			},
			target: "target",
			check: func(t *testing.T, doc *Document, before []richtext.Paragraph) {
				got := testParagraphs(doc.Text())
				if len(got) != 1 || len(got[0].Runs) != 0 || got[0].Style.ID == "" || got[0].Style.ID == "target" {
					t.Fatalf("only deletion left %#v, want one empty paragraph with fresh ID", got)
				}
				if got[0].Style.Heading != 0 {
					t.Fatalf("only deletion retained old style %+v", got[0].Style)
				}
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			originalText := richtext.TextOf(test.paragraphs...)
			before := testParagraphs(originalText)
			doc := NewRichDocument(originalText)
			agent := newScriptedAgent()
			session, call := startSession(t, agent, doc, "delete", nil)
			deliverProposal(t, session, call, Proposal{
				ChangeID: "delete", ParagraphID: test.target, NewMarkdown: "",
			}, 1)
			// A second proposal for the deleted ID must not silently move onto
			// the paragraph that takes its position.
			deliverProposal(t, session, call, Proposal{
				ChangeID: "other", ParagraphID: test.target, NewMarkdown: "Other",
			}, 2)
			if err := session.Accept("delete"); err != nil {
				t.Fatal(err)
			}
			test.check(t, doc, before)
			if _, _, _, found := testFindParagraph(doc.Text(), test.target); found {
				t.Fatalf("deleted paragraph ID %q still exists", test.target)
			}
			changes := session.Changes()
			if len(changes) != 1 || changes[0].ChangeID != "other" || !changes[0].Conflict {
				t.Fatalf("remaining deleted-ID proposal = %#v, want conflict", changes)
			}
			if !session.Reject("other") {
				t.Fatal("could not reject remaining conflict")
			}
			doc.Undo()
			if !doc.Text().Equal(originalText) {
				t.Fatalf("Undo did not restore deletion:\ngot  %#v\nwant %#v", testParagraphs(doc.Text()), before)
			}
			finishCall(t, session, call, nil)
		})
	}
}

func TestAgentSessionInvalidMultipleParagraphsAndCompletion(t *testing.T) {
	doc := NewDocument("Original")
	agent := newScriptedAgent()
	session, call := startSession(t, agent, doc, "replace", nil)
	id := testParagraphIDs(doc.Text())[0]
	call.out <- Proposal{ChangeID: "bad", ParagraphID: id, NewMarkdown: "First\n\nSecond"}
	wait.Until(t, "invalid proposal error", func() bool {
		session.Drain()
		return session.Err() != nil
	})
	if err := session.Err(); err == nil || !strings.Contains(err.Error(), "exactly one paragraph") {
		t.Fatalf("invalid proposal error = %v", err)
	}
	if len(session.Changes()) != 0 {
		t.Fatalf("invalid proposal entered review: %#v", session.Changes())
	}
	if got := doc.Markdown(); got != "Original" || doc.CanUndo() {
		t.Fatalf("invalid proposal changed document: Markdown %q CanUndo %v", got, doc.CanUndo())
	}

	backendErr := errors.New("backend failed")
	finishCall(t, session, call, backendErr)
	if session.Running() || !session.Done() {
		t.Fatalf("completion state Running=%v Done=%v", session.Running(), session.Done())
	}
	if !errors.Is(session.Err(), backendErr) {
		t.Fatalf("completion error %v does not wrap backend error", session.Err())
	}
}

func TestAgentSessionCancelAndStaleGenerationIsolation(t *testing.T) {
	doc := NewDocument("One\n\nTwo")
	agent := newScriptedAgent()
	firstSession, first := startSession(t, agent, doc, "first request", nil)
	ids := testParagraphIDs(doc.Text())
	deliverProposal(t, firstSession, first, Proposal{ChangeID: "old", ParagraphID: ids[0], NewMarkdown: "Old"}, 1)
	firstSession.Cancel()
	if got := doc.Markdown(); got != "One\n\nTwo" || doc.CanUndo() {
		t.Fatalf("Cancel changed document: Markdown %q CanUndo %v", got, doc.CanUndo())
	}
	if firstSession.Running() || firstSession.Done() || firstSession.Err() != nil || len(firstSession.Changes()) != 0 {
		t.Fatalf("Cancel retained review state: Running=%v Done=%v Err=%v Changes=%#v", firstSession.Running(), firstSession.Done(), firstSession.Err(), firstSession.Changes())
	}
	wait.For(t, "first request cancellation", first.ctx.Done())

	// The session remains reusable while the old agent is still inside Edit.
	if !firstSession.Ask("second request", nil) {
		t.Fatal("new Ask after Cancel was rejected")
	}
	second := wait.For(t, "second agent Edit call", agent.calls)
	first.out <- Proposal{ChangeID: "stale", ParagraphID: ids[1], NewMarkdown: "Stale"}
	oldErr := errors.New("old request failed")
	first.finish <- oldErr
	wait.For(t, "old Edit return", first.returned)
	deliverProposal(t, firstSession, second, Proposal{ChangeID: "new", ParagraphID: ids[1], NewMarkdown: "New"}, 1)
	for _, change := range firstSession.Changes() {
		if change.ChangeID != "new" {
			t.Fatalf("stale generation entered review: %#v", firstSession.Changes())
		}
	}
	if !firstSession.Running() {
		t.Fatal("stale completion stopped the newer request")
	}
	finishCall(t, firstSession, second, nil)
	if errors.Is(firstSession.Err(), oldErr) {
		t.Fatalf("stale completion error contaminated new request: %v", firstSession.Err())
	}
	if err := firstSession.Accept("new"); err != nil {
		t.Fatal(err)
	}
	if got, want := doc.Markdown(), "One\n\nNew"; got != want {
		t.Fatalf("Markdown after stale isolation = %q, want %q", got, want)
	}
}

func TestAgentSessionExplicitEmptyScope(t *testing.T) {
	doc := NewDocument("One\n\nTwo")
	agent := newScriptedAgent()
	scope := []string{}
	session, call := startSession(t, agent, doc, "edit none", scope)
	if call.request.Scope == nil || len(call.request.Scope) != 0 {
		t.Fatalf("explicit empty scope became %#v", call.request.Scope)
	}
	id := testParagraphIDs(doc.Text())[0]
	call.out <- Proposal{ChangeID: "outside", ParagraphID: id, NewMarkdown: "Outside"}
	wait.Until(t, "scope rejection", func() bool {
		session.Drain()
		return session.Err() != nil
	})
	if err := session.Err(); err == nil || !strings.Contains(err.Error(), "outside the requested scope") {
		t.Fatalf("scope error = %v", err)
	}
	if len(session.Changes()) != 0 || doc.Markdown() != "One\n\nTwo" || doc.CanUndo() {
		t.Fatalf("out-of-scope proposal had an effect: Changes=%#v Markdown=%q CanUndo=%v", session.Changes(), doc.Markdown(), doc.CanUndo())
	}
	finishCall(t, session, call, nil)
}

func TestAgentSessionRejectsInvalidAsk(t *testing.T) {
	agent := newScriptedAgent()
	session := NewAgentSession(NewDocument("One"), agent, ui.Services{})
	if session.Ask(" \n\t ", nil) {
		t.Fatal("Ask accepted an empty instruction")
	}
	select {
	case <-agent.calls:
		t.Fatal("empty instruction started an agent")
	default:
	}
	if !session.Ask("valid", nil) {
		t.Fatal("valid Ask was rejected")
	}
	call := wait.For(t, "agent Edit call", agent.calls)
	if session.Ask("another", nil) {
		t.Fatal("Ask started while the request was running")
	}
	call.out <- Proposal{Done: true}
	wait.Until(t, "Done proposal", func() bool {
		session.Drain()
		return session.Done()
	})
	if session.Running() {
		t.Fatal("Done proposal left the session running")
	}
	wait.For(t, "Done request cancellation", call.ctx.Done())
	call.finish <- nil
	wait.For(t, "Edit return after Done", call.returned)
}

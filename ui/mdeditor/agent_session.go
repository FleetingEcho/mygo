package mdeditor

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// Change is one proposed paragraph replacement awaiting review. The original
// Markdown is the paragraph's text in the request snapshot, not its text after
// a later edit. Conflict reports that the identified paragraph changed or
// disappeared before the proposal could be applied.
type Change struct {
	ChangeID, ParagraphID         string
	OriginalMarkdown, NewMarkdown string
	Conflict                      bool
}

// AgentSession runs one streamed agent request at a time and holds its
// proposals for review. Proposals never edit the document or its undo history.
// Ask, Drain and the review commands are intended for the UI thread; their
// state is nevertheless locked so workers and observers cannot race them.
type AgentSession struct {
	mu       sync.Mutex
	doc      *Document
	agent    Agent
	services ui.Services // Services itself holds only a weak window pointer.

	generation uint64
	request    *agentRequest
	queue      []agentDelivery
	pending    []pendingChange
	running    bool
	done       bool
	err        error
	nextChange uint64
}

type agentRequest struct {
	cancel   context.CancelFunc
	snapshot richtext.Text
	scope    map[string]struct{} // nil means every paragraph in the snapshot
}

type agentDelivery struct {
	generation uint64
	proposal   Proposal
	completion bool
	err        error
}

type pendingChange struct {
	Change
	original    richtext.Text // one immutable paragraph from the request snapshot
	replacement richtext.Text // one parsed paragraph; unused when deleting
	delete      bool
}

type paragraphLocation struct {
	text       richtext.Text
	paragraph  richtext.Paragraph
	start, end int
}

// NewAgentSession returns a review session for doc and agent. A nil doc is an
// empty document; a nil agent makes every Ask return false.
func NewAgentSession(doc *Document, agent Agent, services ui.Services) *AgentSession {
	if doc == nil {
		doc = NewDocument("")
	}
	return &AgentSession{doc: doc, agent: agent, services: services}
}

// Ask starts agent.Edit in a worker. scope is copied: nil means all paragraph
// IDs in the immutable request snapshot, while an explicit empty scope permits
// no paragraph proposals. Ask rejects an empty instruction or a running request.
func (s *AgentSession) Ask(instruction string, scope []string) bool {
	if s == nil {
		return false
	}
	instruction = strings.TrimSpace(instruction)
	if instruction == "" || s.agent == nil {
		return false
	}

	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return false
	}
	if s.request != nil && s.request.cancel != nil {
		// A Done proposal may have stopped Running before Edit returned.
		s.request.cancel()
	}

	rich := s.doc.ensure()
	rich.IdentifyParagraphs(rand.Text)
	snapshot := rich.Text()
	allIDs := paragraphIDs(snapshot)

	var requestScope []string
	var allowed map[string]struct{}
	if scope == nil {
		requestScope = allIDs
	} else {
		requestScope = append([]string{}, scope...) // Preserve non-nil empty.
		allowed = make(map[string]struct{}, len(scope))
		for _, id := range scope {
			allowed[id] = struct{}{}
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	s.generation++
	generation := s.generation
	s.request = &agentRequest{cancel: cancel, snapshot: snapshot, scope: allowed}
	s.queue = nil
	s.pending = nil
	s.running = true
	s.done = false
	s.err = nil

	request := Request{
		Instruction: instruction,
		Markdown:    snapshot.Markdown(),
		Scope:       requestScope,
		Paragraphs:  paragraphRequests(snapshot),
	}
	agent := s.agent
	services := s.services
	raw := make(chan Proposal)
	finished := make(chan error, 1)
	s.mu.Unlock()

	// Edit owns neither raw nor the UI. The forwarding goroutine alone turns
	// its stream into deliveries, and invalidates once for every proposal and
	// for the final completion, even when a newer generation makes it stale.
	go func() {
		finished <- agent.Edit(ctx, request, raw)
		close(raw)
	}()
	go func() {
		for proposal := range raw {
			s.enqueue(agentDelivery{generation: generation, proposal: proposal})
			services.Invalidate()
		}
		err := <-finished
		s.enqueue(agentDelivery{generation: generation, completion: true, err: err})
		services.Invalidate()
	}()
	return true
}

// enqueue is the worker-facing part of the session. It touches only locked
// delivery state, never the document or review state.
func (s *AgentSession) enqueue(delivery agentDelivery) {
	s.mu.Lock()
	if delivery.generation == s.generation && s.request != nil {
		s.queue = append(s.queue, delivery)
	}
	s.mu.Unlock()
}

// Drain delivers every currently queued proposal and completion without
// blocking. Call it from the UI thread when Services.Invalidate schedules a
// frame. Events belonging to canceled or superseded requests are ignored.
func (s *AgentSession) Drain() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	queue := s.queue
	s.queue = nil
	for _, delivery := range queue {
		if delivery.generation != s.generation || s.request == nil || s.done {
			continue
		}
		if delivery.completion {
			s.completeLocked(delivery.err)
			continue
		}
		if delivery.proposal.Done {
			s.completeLocked(nil)
			continue
		}
		s.proposeLocked(delivery.proposal)
	}
}

func (s *AgentSession) completeLocked(err error) {
	s.running = false
	s.done = true
	if err != nil {
		s.recordErrorLocked(err)
	}
	if s.request.cancel != nil {
		// In particular, a Done proposal tells an agent to stop sending.
		s.request.cancel()
	}
}

func (s *AgentSession) proposeLocked(proposal Proposal) {
	if proposal.ParagraphID == "" {
		s.recordErrorLocked(errors.New("agent proposal has no paragraph ID"))
		return
	}
	if s.request.scope != nil {
		if _, ok := s.request.scope[proposal.ParagraphID]; !ok {
			s.recordErrorLocked(fmt.Errorf("agent proposal for %q is outside the requested scope", proposal.ParagraphID))
			return
		}
	}
	original, ok := findParagraph(s.request.snapshot, proposal.ParagraphID)
	if !ok {
		s.recordErrorLocked(fmt.Errorf("agent proposal names unknown paragraph %q", proposal.ParagraphID))
		return
	}

	change := pendingChange{
		Change: Change{
			ChangeID:         proposal.ChangeID,
			ParagraphID:      proposal.ParagraphID,
			OriginalMarkdown: paragraphText(original.paragraph).Markdown(),
			NewMarkdown:      proposal.NewMarkdown,
		},
		original: paragraphText(original.paragraph),
	}
	if proposal.NewMarkdown == "" {
		change.delete = true
	} else {
		change.replacement = richtext.ParseMarkdown(proposal.NewMarkdown)
		if change.replacement.ParagraphCount() != 1 {
			s.recordErrorLocked(fmt.Errorf("agent proposal for %q must contain exactly one paragraph", proposal.ParagraphID))
			return
		}
	}
	if change.ChangeID == "" {
		change.ChangeID = s.nextChangeIDLocked()
	} else if s.indexPendingLocked(change.ChangeID) >= 0 {
		s.recordErrorLocked(fmt.Errorf("agent proposal repeats change ID %q", change.ChangeID))
		return
	}

	if current, found := findParagraph(s.doc.ensure().Text(), change.ParagraphID); !found || !paragraphText(current.paragraph).Equal(change.original) {
		change.Conflict = true
	}
	s.pending = append(s.pending, change)
}

func (s *AgentSession) nextChangeIDLocked() string {
	for {
		s.nextChange++
		id := fmt.Sprintf("change-%d", s.nextChange)
		if s.indexPendingLocked(id) < 0 {
			return id
		}
	}
}

func (s *AgentSession) recordErrorLocked(err error) {
	if s.err == nil {
		s.err = err
	} else {
		s.err = errors.Join(s.err, err)
	}
}

// Running reports whether the current request still needs its completion
// drained. Completion (including a Done proposal) stops it without accepting
// any pending change.
func (s *AgentSession) Running() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

// Done reports whether the current request's completion has been drained.
func (s *AgentSession) Done() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.done
}

// Changes returns an ordered snapshot of the pending review.
func (s *AgentSession) Changes() []Change {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	changes := make([]Change, len(s.pending))
	for i := range s.pending {
		changes[i] = s.pending[i].Change
	}
	return changes
}

// Err returns asynchronous agent and proposal errors, joined in arrival order.
func (s *AgentSession) Err() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

// Accept applies one non-conflicting proposal as exactly one document edit.
// Its target is located afresh, so edits outside that paragraph are allowed.
// A target-paragraph edit or deletion instead leaves the change pending and
// marked Conflict.
func (s *AgentSession) Accept(changeID string) error {
	if s == nil {
		return errors.New("agent review: nil session")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	index := s.indexPendingLocked(changeID)
	if index < 0 {
		return fmt.Errorf("agent review: unknown change %q", changeID)
	}
	change := &s.pending[index]
	if change.Conflict {
		err := fmt.Errorf("agent review: change %q conflicts with the current document", changeID)
		s.recordErrorLocked(err)
		return err
	}

	accepted := false
	var conflict error
	s.doc.ensure().Edit(func(edit *richtext.Edit) {
		location, ok := findParagraph(edit.Text(), change.ParagraphID)
		if !ok {
			conflict = fmt.Errorf("agent review: paragraph %q no longer exists", change.ParagraphID)
			change.Conflict = true
			return
		}
		if !paragraphText(location.paragraph).Equal(change.original) {
			conflict = fmt.Errorf("agent review: paragraph %q changed since the request", change.ParagraphID)
			change.Conflict = true
			return
		}
		applyPending(edit, location, change)
		accepted = true
	})
	if conflict != nil {
		s.recordErrorLocked(conflict)
		return conflict
	}
	if !accepted {
		return errors.New("agent review: change was not applied")
	}
	s.pending = removePending(s.pending, index)
	s.markMissingConflictsLocked()
	return nil
}

// AcceptAll applies every currently non-conflicting change in proposal order
// as one undo step. Conflicts remain pending and are never overwritten.
func (s *AgentSession) AcceptAll() error {
	if s == nil {
		return errors.New("agent review: nil session")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.pending) == 0 {
		return nil
	}

	accepted := make([]bool, len(s.pending))
	s.doc.ensure().Edit(func(edit *richtext.Edit) {
		for i := range s.pending {
			change := &s.pending[i]
			if change.Conflict {
				continue
			}
			location, ok := findParagraph(edit.Text(), change.ParagraphID)
			if !ok || !paragraphText(location.paragraph).Equal(change.original) {
				change.Conflict = true
				continue
			}
			applyPending(edit, location, change)
			accepted[i] = true
		}
	})

	kept := s.pending[:0]
	for i := range s.pending {
		if !accepted[i] {
			kept = append(kept, s.pending[i])
		}
	}
	s.pending = kept
	s.markMissingConflictsLocked()

	conflicts := 0
	for i := range s.pending {
		if s.pending[i].Conflict {
			conflicts++
		}
	}
	if conflicts != 0 {
		err := fmt.Errorf("agent review: %d change(s) conflict with the current document", conflicts)
		s.recordErrorLocked(err)
		return err
	}
	return nil
}

// Reject removes a pending change without touching document text or history.
func (s *AgentSession) Reject(changeID string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	index := s.indexPendingLocked(changeID)
	if index < 0 {
		return false
	}
	s.pending = removePending(s.pending, index)
	return true
}

// RejectAll clears the review without touching document text or history.
func (s *AgentSession) RejectAll() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.pending = nil
	s.mu.Unlock()
}

// Cancel invalidates the current generation, cancels its agent and clears all
// review state. Already queued or future worker results cannot affect a later
// Ask, and Cancel never changes document text or history.
func (s *AgentSession) Cancel() {
	if s == nil {
		return
	}
	s.mu.Lock()
	cancel := context.CancelFunc(nil)
	if s.request != nil {
		cancel = s.request.cancel
	}
	s.generation++
	s.request = nil
	s.queue = nil
	s.pending = nil
	s.running = false
	s.done = false
	s.err = nil
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (s *AgentSession) indexPendingLocked(changeID string) int {
	for i := range s.pending {
		if s.pending[i].ChangeID == changeID {
			return i
		}
	}
	return -1
}

// markMissingConflictsLocked notices IDs removed by an accepted change. Other
// kinds of outside edit are checked against the original when accepted.
func (s *AgentSession) markMissingConflictsLocked() {
	text := s.doc.ensure().Text()
	for i := range s.pending {
		if _, ok := findParagraph(text, s.pending[i].ParagraphID); !ok {
			s.pending[i].Conflict = true
		}
	}
}

func removePending(pending []pendingChange, index int) []pendingChange {
	copy(pending[index:], pending[index+1:])
	var zero pendingChange
	pending[len(pending)-1] = zero
	return pending[:len(pending)-1]
}

// applyPending mutates only the identified paragraph. edit groups this and any
// style repair into the caller's single undo step.
func applyPending(edit *richtext.Edit, location paragraphLocation, change *pendingChange) {
	if !change.delete {
		var replacement richtext.Paragraph
		for _, paragraph := range change.replacement.Paragraphs() {
			replacement = paragraph
			break
		}
		edit.Replace(location.start, location.end, change.replacement)
		// Text.Replace deliberately derives empty replacements' style from the
		// old text. An agent replacement (notably a rule) has its own style.
		edit.FormatParagraphs(location.start, location.start, func(style *richtext.ParagraphStyle) {
			id := style.ID
			*style = replacement.Style
			style.ID = id
		})
		return
	}

	text := location.text
	switch {
	case text.ParagraphCount() == 1:
		// Rich text always has one paragraph. Delete the only paragraph's
		// contents and give its remaining empty paragraph a fresh identity.
		edit.Replace(location.start, location.end, richtext.Text{})
		edit.FormatParagraphs(0, 0, func(style *richtext.ParagraphStyle) {
			*style = richtext.ParagraphStyle{ID: rand.Text()}
		})
	case location.end < text.Len():
		// Deleting a paragraph and its following newline keeps the next
		// paragraph, including when the deleted paragraph was the first.
		nextStart, _ := text.ParagraphRange(location.end + 1)
		next := paragraphAt(text, nextStart)
		edit.Replace(location.start, location.end+1, richtext.Text{})
		edit.FormatParagraphs(location.start, location.start, func(style *richtext.ParagraphStyle) {
			*style = next.Style
		})
	default:
		// At the end, remove the preceding newline instead. Restoring the
		// previous style is essential when that previous paragraph is empty.
		previousStart, _ := text.ParagraphRange(location.start - 1)
		previous := paragraphAt(text, previousStart)
		edit.Replace(location.start-1, location.end, richtext.Text{})
		edit.FormatParagraphs(previousStart, previousStart, func(style *richtext.ParagraphStyle) {
			*style = previous.Style
		})
	}
}

func findParagraph(text richtext.Text, id string) (paragraphLocation, bool) {
	for start, paragraph := range text.Paragraphs() {
		if paragraph.Style.ID != id {
			continue
		}
		_, end := text.ParagraphRange(start)
		return paragraphLocation{text: text, paragraph: paragraph, start: start, end: end}, true
	}
	return paragraphLocation{}, false
}

func paragraphAt(text richtext.Text, start int) richtext.Paragraph {
	for at, paragraph := range text.Paragraphs() {
		if at == start {
			return paragraph
		}
	}
	return richtext.Paragraph{}
}

// paragraphText makes the visible paragraph value used for conflict checks.
// It intentionally excludes paragraph identity outside this paragraph and
// document position, allowing unrelated edits and list renumbering.
func paragraphText(paragraph richtext.Paragraph) richtext.Text {
	return richtext.TextOf(paragraph)
}

func paragraphRequests(text richtext.Text) []ParagraphRequest {
	requests := make([]ParagraphRequest, 0, text.ParagraphCount())
	for _, paragraph := range text.Paragraphs() {
		requests = append(requests, ParagraphRequest{ID: paragraph.Style.ID, Markdown: paragraphText(paragraph).Markdown()})
	}
	return requests
}

func paragraphIDs(text richtext.Text) []string {
	ids := make([]string, 0, text.ParagraphCount())
	for _, paragraph := range text.Paragraphs() {
		ids = append(ids, paragraph.Style.ID)
	}
	return ids
}

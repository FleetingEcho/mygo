package mdeditor

import "context"

// Agent proposes scoped document edits. Implementations live in applications
// or adapter plugins, not in mdeditor, which has no model SDK dependency.
type Agent interface {
	// Edit streams proposals for an instruction. Markdown and the immutable
	// scope identify the source snapshot. Edit runs off the main thread. It
	// must close no channel: the session owns and closes out after Edit returns.
	Edit(ctx context.Context, req Request, out chan<- Proposal) error
}

// AgentFunc adapts a function to Agent.
type AgentFunc func(context.Context, Request, chan<- Proposal) error

// Edit calls f.
func (f AgentFunc) Edit(ctx context.Context, req Request, out chan<- Proposal) error {
	return f(ctx, req, out)
}

// Request is an immutable snapshot of one editing instruction. Scope contains
// application paragraph IDs. Markdown does not itself preserve those IDs;
// adapters should send a structured mapping alongside it rather than infer
// identity from paragraph positions.
type Request struct {
	Instruction string
	Markdown    string
	Scope       []string
	// Paragraphs maps stable IDs to each paragraph's snapshot Markdown,
	// including paragraphs outside Scope. Adapters use this structured map,
	// never positions inferred from Markdown after an ID-stripping export.
	Paragraphs []ParagraphRequest
}

// ParagraphRequest is one paragraph of a Request's immutable snapshot.
type ParagraphRequest struct {
	ID, Markdown string
}

// Proposal replaces one identified paragraph. ChangeID distinguishes repeated
// proposals for the same paragraph; backends may leave it empty and let the
// session assign one. Done reports completion without changing any text.
type Proposal struct {
	ChangeID, ParagraphID string
	NewMarkdown           string
	Done                  bool
}

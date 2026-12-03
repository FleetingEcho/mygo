# Claude Markdown-editor adapter

`plugins/mdeditor-claude` is an optional, standard-library-only adapter between
Anthropic's Messages API and [`ui/mdeditor`](../ui/markdown-editor.md). It has no
SDK, global credential store, implicit network initialization or dependency on
MyGo's document model beyond the public protocol.

```go
import claude "github.com/egoist/mygo/plugins/mdeditor-claude"

agent, err := claude.New(claude.Options{
	APIKey: os.Getenv("ANTHROPIC_API_KEY"),
	Model:  configuredModel, // required; no silently changing default
})
if err != nil {
	// Ask for configuration before opening the editor's agent UI.
}

view := mdeditor.Editor(c, doc, mdeditor.Options{
	Preset: mdeditor.AgentPreset,
	Agent:  agent,
	OnError: func(err error) { log.Print(err) },
})
```

`Options` also accepts a BaseURL, `http.Client`, system-prompt prefix and
MaxTokens (default 4096). BaseURL and `HTTPClient` support an enterprise proxy
and deterministic `httptest` coverage. No request is made until the user sends
an instruction.

## Protocol and review safety

The adapter POSTs to `/v1/messages` with `anthropic-version: 2023-06-01`. Its
user payload is JSON containing the instruction and **only the scoped
paragraphs' ID/Markdown pairs**. The model is asked to return JSON changes with
paragraph IDs and one-paragraph Markdown replacements.

Returned text is parsed as JSON (an optional JSON fence is accepted), then each
proposal goes through `mdeditor.AgentSession`. The session independently checks
IDs, scope, base text and Markdown structure before offering review. Acceptance,
rejection, conflicts, undo, cancellation and stale-generation handling remain
in `ui/mdeditor`, not the provider.

Provider/context errors propagate through `Options.OnError`. Cancellation uses
the request context and can interrupt both the HTTP request and proposal
delivery. API keys are sent only in `x-api-key` and are not included in adapter
errors.

Remote models receive document contents. Select a nil scope for the whole
document or a non-empty edit selection to limit disclosure to those paragraph
IDs. Even a scoped request sends its instruction to the configured endpoint.
No live API test or credential is required by this repository.

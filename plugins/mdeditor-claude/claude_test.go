package claude

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui/mdeditor"
)

func TestNewValidation(t *testing.T) {
	if _, err := New(Options{}); err == nil {
		t.Fatal("missing API key was accepted")
	}
	if _, err := New(Options{APIKey: "secret"}); err == nil {
		t.Fatal("missing model was accepted")
	}
}

func TestClientEdit(t *testing.T) {
	var requestBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" || r.Header.Get("x-api-key") != "secret" || r.Header.Get("anthropic-version") != "2023-06-01" {
			t.Errorf("request path/headers = %s, %#v", r.URL.Path, r.Header)
		}
		if err := json.NewDecoder(r.Body).Decode(&requestBody); err != nil {
			t.Error(err)
		}
		w.Header().Set("content-type", "application/json")
		io.WriteString(w, `{"content":[{"type":"text","text":"{\"changes\":[{\"paragraph_id\":\"p1\",\"markdown\":\"Updated **text**\"}]}"}]}`)
	}))
	defer server.Close()
	client, err := New(Options{APIKey: "secret", Model: "test-model", BaseURL: server.URL, HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	out := make(chan mdeditor.Proposal, 2)
	err = client.Edit(context.Background(), mdeditor.Request{
		Instruction: "Improve",
		Scope:       []string{"p1"},
		Paragraphs: []mdeditor.ParagraphRequest{
			{ID: "p1", Markdown: "Original"},
			{ID: "p2", Markdown: "Do not send"},
		},
	}, out)
	if err != nil {
		t.Fatal(err)
	}
	close(out)
	if requestBody["model"] != "test-model" || requestBody["max_tokens"] != float64(4096) {
		t.Fatalf("body = %#v", requestBody)
	}
	messages := requestBody["messages"].([]any)
	content := messages[0].(map[string]any)["content"].(string)
	if !strings.Contains(content, "Original") || strings.Contains(content, "Do not send") {
		t.Fatalf("scoped prompt = %s", content)
	}
	proposal := <-out
	if proposal.ParagraphID != "p1" || proposal.NewMarkdown != "Updated **text**" || proposal.ChangeID == "" {
		t.Fatalf("proposal = %#v", proposal)
	}
	if _, ok := <-out; ok {
		t.Fatal("unexpected extra proposal")
	}
}

func TestClientErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, `{"error":{"message":"bad credentials"}}`)
	}))
	defer server.Close()
	client, _ := New(Options{APIKey: "do-not-log-me", Model: "model", BaseURL: server.URL, HTTPClient: server.Client()})
	out := make(chan mdeditor.Proposal, 1)
	err := client.Edit(context.Background(), mdeditor.Request{Instruction: "Edit"}, out)
	if err == nil || !strings.Contains(err.Error(), "bad credentials") || strings.Contains(err.Error(), "do-not-log-me") {
		t.Fatalf("error = %v", err)
	}
}

func TestClientCancellationAndFence(t *testing.T) {
	client, _ := New(Options{APIKey: "key", Model: "model", BaseURL: "http://127.0.0.1:1"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	out := make(chan mdeditor.Proposal, 1)
	if err := client.Edit(ctx, mdeditor.Request{Instruction: "Edit"}, out); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation = %v", err)
	}
	if got := trimJSONFence("```json\n{\"changes\":[]}\n```"); got != `{"changes":[]}` {
		t.Fatalf("trimJSONFence = %q", got)
	}
}

// Package claude adapts Anthropic's Messages API to mdeditor.Agent. It uses
// only Go's standard library; applications import it explicitly and provide
// their own API key and model.
package claude

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/egoist/mygo/ui/mdeditor"
)

const defaultBaseURL = "https://api.anthropic.com"

// Options configure a Client. BaseURL and HTTPClient are useful for tests and
// compatible proxies. APIKey and Model are required.
type Options struct {
	APIKey, Model string
	BaseURL       string
	System        string
	HTTPClient    *http.Client
	MaxTokens     int
}

// Client is an mdeditor.Agent backed by Claude Messages.
type Client struct {
	key, model, baseURL, system string
	client                      *http.Client
	maxTokens                   int
}

// New validates options and returns a Claude agent.
func New(options Options) (*Client, error) {
	if strings.TrimSpace(options.APIKey) == "" {
		return nil, errors.New("mdeditor-claude: APIKey is required")
	}
	if strings.TrimSpace(options.Model) == "" {
		return nil, errors.New("mdeditor-claude: Model is required")
	}
	base := strings.TrimRight(strings.TrimSpace(options.BaseURL), "/")
	if base == "" {
		base = defaultBaseURL
	}
	client := options.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	maxTokens := options.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 4096
	}
	return &Client{key: options.APIKey, model: options.Model, baseURL: base, system: options.System,
		client: client, maxTokens: maxTokens}, nil
}

// Edit requests a JSON array of paragraph replacements and streams them to
// the mdeditor review session. Model output is never applied directly: the
// session validates IDs and parses each replacement before review.
func (c *Client) Edit(ctx context.Context, request mdeditor.Request, out chan<- mdeditor.Proposal) error {
	if strings.TrimSpace(request.Instruction) == "" {
		return errors.New("mdeditor-claude: empty instruction")
	}
	blocks := make([]mdeditor.ParagraphRequest, 0, len(request.Scope))
	byID := make(map[string]mdeditor.ParagraphRequest, len(request.Paragraphs))
	for _, paragraph := range request.Paragraphs {
		byID[paragraph.ID] = paragraph
	}
	for _, id := range request.Scope {
		paragraph, ok := byID[id]
		if !ok {
			return fmt.Errorf("mdeditor-claude: scope paragraph %q has no snapshot", id)
		}
		blocks = append(blocks, paragraph)
	}
	payload := struct {
		Instruction string                      `json:"instruction"`
		Paragraphs  []mdeditor.ParagraphRequest `json:"paragraphs"`
	}{request.Instruction, blocks}
	document, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	system := strings.TrimSpace(c.system + "\nYou edit a rich-text document one paragraph at a time. Respond with JSON only, no Markdown fence: {\"changes\":[{\"paragraph_id\":\"stable ID\",\"markdown\":\"one paragraph of replacement Markdown\"}]}. Use only supplied IDs. Do not add commentary. To delete a paragraph, use an empty markdown string. Never rewrite unrelated paragraphs.")
	body := struct {
		Model     string `json:"model"`
		MaxTokens int    `json:"max_tokens"`
		System    string `json:"system"`
		Messages  []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}{Model: c.model, MaxTokens: c.maxTokens, System: system}
	body.Messages = append(body.Messages, struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}{Role: "user", Content: string(document)})
	wire, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/messages", bytes.NewReader(wire))
	if err != nil {
		return err
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("x-api-key", c.key)
	response, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if err != nil {
		return err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("mdeditor-claude: %s: %s", response.Status, apiError(data))
	}
	var message struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(data, &message); err != nil {
		return fmt.Errorf("mdeditor-claude: decode response: %w", err)
	}
	var text strings.Builder
	for _, part := range message.Content {
		if part.Type == "text" {
			text.WriteString(part.Text)
		}
	}
	var answer struct {
		Changes []struct {
			ParagraphID string `json:"paragraph_id"`
			Markdown    string `json:"markdown"`
		} `json:"changes"`
	}
	if err := json.Unmarshal([]byte(trimJSONFence(text.String())), &answer); err != nil {
		return fmt.Errorf("mdeditor-claude: model did not return review JSON: %w", err)
	}
	for i, change := range answer.Changes {
		if change.ParagraphID == "" {
			return errors.New("mdeditor-claude: model returned a change without paragraph_id")
		}
		proposal := mdeditor.Proposal{ChangeID: fmt.Sprintf("claude-%d", i+1), ParagraphID: change.ParagraphID, NewMarkdown: change.Markdown}
		select {
		case out <- proposal:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func trimJSONFence(s string) string {
	s = strings.TrimSpace(s)
	if before, after, ok := strings.Cut(s, "```"); ok && before == "" {
		s = strings.TrimPrefix(after, "json")
		if i := strings.LastIndex(s, "```"); i >= 0 {
			s = s[:i]
		}
	}
	return strings.TrimSpace(s)
}

func apiError(data []byte) string {
	var response struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(data, &response) == nil && response.Error.Message != "" {
		return response.Error.Message
	}
	const limit = 512
	if len(data) > limit {
		data = data[:limit]
	}
	return strings.TrimSpace(string(data))
}

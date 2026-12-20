package richtext

import "testing"

func TestMarkdownPlainURLWithEscapes(t *testing.T) {
	for _, text := range []string{
		"[https://example.com/]",
		"https://example.com/a*b",
		"中文 [HTTP://example.org/]",
		"www.example.org/a*b",
		"ftp://example.org/a~b",
	} {
		md := NewText(text).Markdown()
		if got := ParseMarkdown(md).String(); got != text {
			t.Errorf("%q parsed as %q, want %q", md, got, text)
		}
	}
}

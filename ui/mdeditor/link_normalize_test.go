package mdeditor

import "testing"

func TestNormalizeLinkURL(t *testing.T) {
	for typed, want := range map[string]string{
		"example.com":             "https://example.com",
		"  example.com/page  ":    "https://example.com/page",
		"www.example.com":         "https://www.example.com",
		"sub.example.co.uk/a?b=1": "https://sub.example.co.uk/a?b=1",
		"example.com:8080/x":      "https://example.com:8080/x",
		"localhost:3000":          "https://localhost:3000",
		"https://example.com":     "https://example.com",
		"http://example.com":      "http://example.com",
		"mailto:a@b.com":          "mailto:a@b.com",
		"a@b.com":                 "mailto:a@b.com",
		"#section":                "#section",
		"/docs/readme.md":         "/docs/readme.md",
		"./notes.md":              "./notes.md",
		"notes.md":                "notes.md",
		"docs/notes.md":           "docs/notes.md",
		"image.png":               "image.png",
		"two words.com":           "two words.com",
		"":                        "",
		"word":                    "word",
		"tel:+123456":             "tel:+123456",
	} {
		if got := normalizeLinkURL(typed); got != want {
			t.Errorf("normalizeLinkURL(%q) = %q, want %q", typed, got, want)
		}
	}
}

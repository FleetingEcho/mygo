package syntax

import "testing"

func TestJSXTagNames(t *testing.T) {
	for _, name := range []string{"jsx", "tsx"} {
		language := LanguageNamed(name)
		if language == nil {
			t.Fatalf("LanguageNamed(%q) = nil", name)
		}
		line := `return <Box>"<no>"</Box>`
		tokens, _ := language.Tokenizer.Tokenize(line, 0, nil)
		tags, start := []string{}, 0
		for _, token := range tokens {
			if token.Kind == TokenTag {
				tags = append(tags, line[start:token.End])
			}
			start = token.End
		}
		if len(tags) != 2 || tags[0] != "Box" || tags[1] != "Box" {
			t.Errorf("%s tags = %q, want Box twice", name, tags)
		}
	}
}

package richtext

import (
	"strings"
	"testing"
)

const readmeBanner = `<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/graph.png">
    <source media="(prefers-color-scheme: light)" srcset="docs/screenshots/graph.png">
    <img src="docs/screenshots/graph.png" alt="Graph: commit activity">
  </picture>
</p>`

// A <picture> shows its <img>, as the README of a project with a dark and a
// light screenshot has one, instead of the block's source.
func TestPictureShowsItsImage(t *testing.T) {
	if needsSource(readmeBanner) {
		t.Fatal("a picture with a <source> is shown as source")
	}
	runs, ok := loneImage(readmeBanner)
	if !ok {
		t.Fatal("the picture is not an image")
	}
	at := runs[0].Attributes.Attachment
	if at.URL != "docs/screenshots/graph.png" || at.Name != "Graph: commit activity" {
		t.Errorf("image = %q %q", at.URL, at.Name)
	}
}

// What the editor cannot show of a picture, its <source> for each color scheme,
// is written back, so that editing the paragraph does not lose it.
func TestPictureIsWrittenBackWithItsSources(t *testing.T) {
	text := ParseMarkdownWith(readmeBanner, MarkdownOptions{Extensions: true})
	got := text.Markdown()
	for _, want := range []string{`<picture>`, `prefers-color-scheme: dark`, `prefers-color-scheme: light`, `<img src="docs/screenshots/graph.png"`, `</picture>`, `align="center"`} {
		if !strings.Contains(got, want) {
			t.Errorf("written back without %q:\n%s", want, got)
		}
	}
	// And reading what was written gives the same picture again.
	again := ParseMarkdownWith(got, MarkdownOptions{Extensions: true}).Markdown()
	if again != got {
		t.Errorf("not stable:\n%s\n---\n%s", got, again)
	}
}

// A picture with nothing to show stays source.
func TestPictureWithoutImageStaysSource(t *testing.T) {
	if !needsSource(`<picture><source srcset="a.png"></picture>`) {
		t.Error("a picture with no <img> shows nothing, which is source")
	}
}

// Elements the text shows as it shows their neighbors are shown, not source.
func TestCommonHTMLElementsAreShown(t *testing.T) {
	for _, s := range []string{
		`<section><h2>Title</h2><p>body</p></section>`,
		`<article><p>body</p></article>`,
		`<header><h1>Name</h1></header>`,
		`<footer>foot</footer>`,
		`<nav><a href="#a">a</a></nav>`,
		`<main><aside>side</aside></main>`,
		`<address>Street 1</address>`,
		`<dl><dt>Term</dt><dd>Meaning</dd></dl>`,
		`Press <kbd>Ctrl</kbd>+<kbd>C</kbd>`,
		`<cite>Book</cite> and <dfn>term</dfn>`,
		`<var>x</var> and <samp>out</samp>`,
		`<abbr>HTML</abbr>`,
		`<time>New Year</time>`,
		`<table><thead><tr><th>h</th></tr></thead><tfoot><tr><td>f</td></tr></tfoot></table>`,
	} {
		if needsSource(s) {
			t.Errorf("%q is shown as source", s)
		}
	}
}

// What the text would lose stays source: an attribute with a meaning, and the
// elements that do not read as text at all.
func TestHTMLThatWouldBeLostStaysSource(t *testing.T) {
	for _, s := range []string{
		`<abbr title="HyperText Markup Language">HTML</abbr>`,
		`<time datetime="2026-01-01">New Year</time>`,
		`<details><summary>More</summary>hidden</details>`,
		`<iframe src="https://example.com"></iframe>`,
		`<svg width="10" height="10"><circle r="4"/></svg>`,
		`<!-- a comment -->`,
		`<form><input type="text"></form>`,
		`<object data="a.svg"></object>`,
	} {
		if !needsSource(s) {
			t.Errorf("%q is shown, and would be lost", s)
		}
	}
}

// A video or an audio the text cannot play is a box that names its file, and
// the element is written back as it was, controls and sources included.
func TestPlayersShowTheirFileAndAreWrittenBack(t *testing.T) {
	for _, tc := range []struct{ md, name, keep string }{
		{"<video src=\"docs/demo.mp4\" controls width=\"400\">\n</video>", "Video: demo.mp4", `controls`},
		{"<video controls>\n<source src=\"clip.webm?raw=1\" type=\"video/webm\">\n</video>", "Video: clip.webm", `type="video/webm"`},
		{"<audio controls>\n<source src=\"a.mp3\">\n</audio>", "Audio: a.mp3", `<audio`},
	} {
		if needsSource(tc.md) {
			t.Errorf("%q is shown as source", tc.md)
			continue
		}
		text := ParseMarkdownWith(tc.md, MarkdownOptions{Extensions: true})
		var name string
		for _, p := range text.Paragraphs() {
			for _, r := range p.Runs {
				if at := r.Attributes.Attachment; at != nil {
					name = at.Name
				}
			}
		}
		if name != tc.name {
			t.Errorf("%q shows %q, want %q", tc.md, name, tc.name)
		}
		if got := text.Markdown(); !strings.Contains(got, tc.keep) {
			t.Errorf("%q written back as %q, which lost %q", tc.md, got, tc.keep)
		}
	}
}

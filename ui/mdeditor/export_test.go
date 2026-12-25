package mdeditor

import (
	"image"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
	xhtml "golang.org/x/net/html"
)

// exportedBody returns what is in the page's <main>.
func exportedBody(t *testing.T, page string) string {
	t.Helper()
	_, body, ok := strings.Cut(page, "<main>\n")
	body, _, closed := strings.Cut(body, "</main>")
	if !ok || !closed {
		t.Fatalf("no body in %s", page)
	}
	return body
}

func TestExportHTML(t *testing.T) {
	picture := []byte("\x89PNG\r\n\x1a\nrest")
	for _, tt := range []struct {
		name, markdown string
		o              ExportOptions
		want           string
	}{
		{"headings and contents", "[TOC]\n\n# A & B\n\n## Two\n\n## Two\n\n[up](#Two-1) [none](#nowhere)", ExportOptions{},
			"<nav class=\"contents\" aria-label=\"Table of contents\">\n<ul>\n<li class=\"level-1\"><a href=\"#a--b\">A &amp; B</a></li>\n<li class=\"level-2\"><a href=\"#two\">Two</a></li>\n<li class=\"level-2\"><a href=\"#two-1\">Two</a></li>\n</ul>\n</nav>\n" +
				"<h1 id=\"a--b\">A &amp; B</h1>\n<h2 id=\"two\">Two</h2>\n<h2 id=\"two-1\">Two</h2>\n<p><a href=\"#two-1\">up</a> <a href=\"#nowhere\">none</a></p>\n"},
		{"lists", "- [ ] a\n  - [x] b\n\n    under b\n- [ ] c\n\n1. one\n2. two", ExportOptions{},
			"<ul class=\"tasks\">\n<li><input type=\"checkbox\" disabled> a\n<ul class=\"tasks\">\n<li><input type=\"checkbox\" disabled checked> b\n<p>under b</p>\n</li>\n</ul>\n</li>\n<li><input type=\"checkbox\" disabled> c</li>\n</ul>\n<ol>\n<li>one</li>\n<li>two</li>\n</ol>\n"},
		{"callout", "> [!WARNING]\n> Hot\n\n> plain\n>\n> > deep", ExportOptions{},
			"<blockquote class=\"callout warning\">\n<p class=\"callout-title\">Warning</p>\n<p>Hot</p>\n</blockquote>\n<blockquote>\n<p>plain</p>\n<blockquote>\n<p>deep</p>\n</blockquote>\n</blockquote>\n"},
		{"table", "| A | B | C |\n| --- | :-: | --: |\n| **x** | a<br>b | 1 |", ExportOptions{},
			"<div class=\"table\"><table>\n<thead>\n<tr><th>A</th><th style=\"text-align:center\">B</th><th style=\"text-align:right\">C</th></tr>\n</thead>\n<tbody>\n<tr><td><strong>x</strong></td><td style=\"text-align:center\">a<br>\nb</td><td style=\"text-align:right\">1</td></tr>\n</tbody>\n</table></div>\n"},
		{"code", "```unknown\na <b>\n\n  c\n```", ExportOptions{}, "<pre><code class=\"language-unknown\">a &lt;b&gt;\n\n  c\n</code></pre>\n"},
		{"code with colors", "```go\nreturn\n```", ExportOptions{}, "<pre><code class=\"language-go\"><span class=\"t1\">return</span>\n</code></pre>\n"},
		{"math", "$a<b$\n\n$$\nx^2\n$$", ExportOptions{}, "<p><code class=\"math\">a&lt;b</code></p>\n<p><code class=\"math display\">x^2</code></p>\n"},
		{"footnotes", "a[^x] b[^y] c[^x] d[^none]\n\n[^y]: why[^z]\n\n[^x]: ex\n\n    more\n\n[^z]: zed\n\n[^q]: unread", ExportOptions{},
			"<p>a<sup><a id=\"fnref:1\" href=\"#fn:1\" role=\"doc-noteref\">1</a></sup> b<sup><a id=\"fnref:2\" href=\"#fn:2\" role=\"doc-noteref\">2</a></sup> c<sup><a id=\"fnref:1:2\" href=\"#fn:1\" role=\"doc-noteref\">1</a></sup> d[^none]</p>\n" +
				"<section class=\"footnotes\" role=\"doc-endnotes\">\n<ol>\n" +
				"<li id=\"fn:1\"><p>ex</p>\n<p>more <a href=\"#fnref:1\" role=\"doc-backlink\" aria-label=\"Back to reference\">↩</a> <a href=\"#fnref:1:2\" role=\"doc-backlink\" aria-label=\"Back to reference\">↩</a></p>\n</li>\n" +
				"<li id=\"fn:2\"><p>why<sup><a id=\"fnref:3\" href=\"#fn:3\" role=\"doc-noteref\">3</a></sup> <a href=\"#fnref:2\" role=\"doc-backlink\" aria-label=\"Back to reference\">↩</a></p>\n</li>\n" +
				"<li id=\"fn:3\"><p>zed <a href=\"#fnref:3\" role=\"doc-backlink\" aria-label=\"Back to reference\">↩</a></p>\n</li>\n" +
				"<li id=\"fn:4\"><p>unread</p>\n</li>\n</ol>\n</section>\n"},
		{"front matter", "---\nsecret: 1\n---\n\ntext", ExportOptions{}, "<p>text</p>\n"},
		{"pictures by reference", "![a](b%20c.png \"T\") <img src=\"d.png\" width=\"30\">", ExportOptions{},
			"<p><img src=\"b%20c.png\" alt=\"a\" title=\"T\"> <img src=\"d.png\" alt=\"\" width=\"30\"></p>\n"},
		{"players", "![clip](a.mp4)\n\n<audio src=\"b.mp3\" autoplay></audio>", ExportOptions{},
			"<p><video controls preload=\"metadata\" src=\"a.mp4\"></video></p>\n<p><audio src=\"b.mp3\" controls=\"\" preload=\"metadata\"></audio></p>\n"},
		{"to print", "![clip](sub/a.mp4) ![gone](x.png) ![](https://example.org/y.png) [file](b.md) [web](https://example.org) [here](#h)\n\n<details><summary>S</summary>\n\nbody\n\n</details>\n\n# H", ExportOptions{Print: true},
			"<p><span class=\"missing\">clip</span> <span class=\"missing\">gone</span> <span class=\"missing\">y.png</span> file <a href=\"https://example.org\">web</a> <a href=\"#h\">here</a></p>\n<details open=\"\"><summary>S</summary>\n<p>body</p>\n</details>\n<h1 id=\"h\">H</h1>\n"},
		{"wiki", "# Other *Part*\n\n[[#Other Part|up]] [[#Nowhere]] [[Note]] [[Page#x|p]] ![[p.png|300]] ![[q.png]]", ExportOptions{
			Page: func(name string) (string, bool) { return "page.html#x", name == "Page#x" },
			Image: func(name string) ([]byte, bool) {
				return picture, name == "p.png"
			}},
			"<h1 id=\"other-part\">Other <em>Part</em></h1>\n<p><a href=\"#other-part\">up</a> #Nowhere Note <a href=\"page.html#x\">p</a> <img src=\"" + dataURI(picture) + "\" alt=\"p.png\" width=\"300\"> <span class=\"missing\">q.png</span></p>\n"},
		{"HTML", "<div align=\"center\" class=\"x\">\n\n<kbd>K</kbd> **b**\n\n</div>\n\n<!-- no -->", ExportOptions{},
			"<div align=\"center\">\n<p><kbd>K</kbd> <strong>b</strong></p>\n</div>\n\n"},
		{"tags left open", "- <b>one\n- two</b></li></ul>\n\nafter", ExportOptions{}, "<ul>\n<li><strong>one</strong></li>\n<li>two</li>\n</ul>\n<p>after</p>\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := exportedBody(t, NewDocument(tt.markdown).ExportHTML(tt.o)); got != tt.want {
				t.Errorf("got\n%s\nwant\n%s", got, tt.want)
			}
		})
	}
}

func TestExportHead(t *testing.T) {
	for _, tt := range []struct {
		markdown, title, lang string
		o                     ExportOptions
	}{
		{"text\n\n## \\<Second> *one*", "&lt;Second&gt; one", "", ExportOptions{Name: "file"}},
		{"正文", "文件", ` lang="zh"`, ExportOptions{Name: "文件"}},
		{"# H", "Given", ` lang="de-AT"`, ExportOptions{Title: "Given", Lang: "de-AT"}},
		{"かな漢字", "Document", ` lang="ja"`, ExportOptions{}},
		{"x", "Document", "", ExportOptions{Lang: `"><script>`}},
	} {
		page := NewDocument(tt.markdown).ExportHTML(tt.o)
		if !strings.HasPrefix(page, "<!DOCTYPE html>\n<html"+tt.lang+">\n") || !strings.Contains(page, "<title>"+tt.title+"</title>") || !strings.Contains(page, `<meta charset="utf-8">`) {
			t.Errorf("%q: %.400s", tt.markdown, page)
		}
	}
}

func TestExportDiagram(t *testing.T) {
	page := NewDocument("```mermaid\ngraph LR\n A[\"</svg><script>x</script>\"] --> B\n```\n\n```mermaid\nsankey-beta\n```").ExportHTML(ExportOptions{})
	body := exportedBody(t, page)
	if !strings.Contains(body, "<figure class=\"diagram\"><svg ") || !strings.Contains(body, "<code class=\"language-mermaid\">") {
		t.Errorf("diagrams: %s", body)
	}
	safePage(t, page)
}

// A picture the document holds itself goes with it, and one of a file only
// through the app, by its plain name.
func TestExportPictures(t *testing.T) {
	text := richtext.TextOf(richtext.Paragraph{Runs: []richtext.Run{{Text: string(richtext.ObjectReplacement),
		Attributes: richtext.Attributes{Attachment: &richtext.Attachment{Image: ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 2, 2))), Name: "own"}}}}})
	if body := exportedBody(t, ExportHTML(text, ExportOptions{Print: true})); !strings.Contains(body, `<img src="data:image/png;base64,`) {
		t.Errorf("the document's own picture: %s", body)
	}
	var asked []string
	source := "![](a%20b.png) ![](http://example.org/x.png) ![](data:image/png;base64,AA) ![](../up.png) ![](//host/share.png) ![](C:\\x.png) <img src=\"e.svg\">"
	body := exportedBody(t, NewDocument(source).ExportHTML(ExportOptions{Image: func(name string) ([]byte, bool) {
		asked = append(asked, name)
		return []byte("no picture"), true
	}}))
	if !slices.Equal(asked, []string{"a b.png", "../up.png", "e.svg"}) {
		t.Errorf("asked for %q", asked)
	}
	if !strings.Contains(body, `src="https://host/share.png"`) || strings.Contains(body, "C:") {
		t.Errorf("addresses: %s", body)
	}
}

// safePage fails the test when a page, as a browser parses it, holds anything
// that runs, loads by itself or leaves the document.
func safePage(t *testing.T, page string) {
	t.Helper()
	root, err := xhtml.Parse(strings.NewReader(page))
	if err != nil {
		t.Fatal(err)
	}
	for n := range root.Descendants() {
		if n.Type != xhtml.ElementNode {
			continue
		}
		inHead := n.Parent != nil && n.Parent.Data == "head"
		switch n.Data {
		case "script", "iframe", "object", "embed", "form", "link", "base", "button", "textarea", "foreignobject", "animate", "set", "use", "math", "template", "noscript":
			t.Errorf("wrote <%s>", n.Data)
		case "style", "meta", "title":
			if !inHead {
				t.Errorf("wrote <%s> in the body", n.Data)
			}
		}
		for _, a := range n.Attr {
			value := strings.ToLower(a.Val)
			if strings.HasPrefix(a.Key, "on") || a.Key == "srcdoc" || a.Key == "autoplay" || a.Key == "formaction" || a.Key == "xlink:href" || a.Key == "background" {
				t.Errorf("wrote %s=%q on <%s>", a.Key, a.Val, n.Data)
			}
			if a.Key == "style" && (strings.Contains(value, "url(") || strings.Contains(value, "position")) {
				t.Errorf("wrote style %q", a.Val)
			}
			if a.Key == "href" || a.Key == "src" || a.Key == "poster" || a.Key == "srcset" {
				u, err := url.Parse(strings.TrimSpace(value))
				if err == nil && !slices.Contains([]string{"", "http", "https", "mailto", "tel", "ftp"}, u.Scheme) && !strings.HasPrefix(value, "data:image/") {
					t.Errorf("wrote %s=%q", a.Key, a.Val)
				}
				if strings.ContainsAny(value, "\t\n\r") || strings.Contains(value, "wiki:") {
					t.Errorf("wrote %s=%q", a.Key, a.Val)
				}
			}
		}
	}
}

var hostile = []string{
	"<script>alert(1)</script>", "<SCRIPT SRC=//evil/x.js></SCRIPT>", "a <script>alert(1)</script> b",
	"<img src=x onerror=alert(1)>", "a <img src=x onerror=alert(1)> b", "<svg onload=alert(1)><script>1</script></svg>", "<svg/onload=alert(1)>",
	"<a href=\"javascript:alert(1)\">x</a>", "[x](javascript:alert(1))", "[x](<java\tscript:alert(1)>)", "<a href=\"java&#10;script:alert(1)\">x</a>", "<a href=\"&#1;javascript:x\">x</a>",
	"[x](JaVaScRiPt:alert(1))", "[x](vbscript:x)", "[x](data:text/html,<script>1</script>)", "![x](javascript:alert(1))", "![x](data:text/html;base64,AAAA)",
	"![\" onerror=\"alert(1)](x.png \"\\\" onload=\\\"x\")", "[x](https://a/\"onclick=\"x)",
	"<iframe srcdoc=\"<script>1</script>\"></iframe>", "<object data=x></object><embed src=x>", "<form action=x><button formaction=javascript:x>b</button></form>",
	"<style>body{background:url(//evil)}</style>", "<div style=\"position:fixed;background:url(//evil)\">x</div>", "<link rel=stylesheet href=//evil><base href=//evil><meta http-equiv=refresh content=0>",
	"<details ontoggle=alert(1) open>x</details>", "<video src=x onerror=alert(1) autoplay><source onerror=x src=javascript:x></video>", "<math><mtext></form><form><mglyph><style></math><img src onerror=alert(1)>",
	"<noscript><p title=\"</noscript><img src=x onerror=alert(1)>\">", "<textarea></textarea><script>x</script>", "<title></title><script>x</script>", "<template><script>x</script></template>",
	"<picture><source srcset=\"javascript:x 1x, data:text/html,x 2x\"><img src=x></picture>", "<picture>\n<source srcset=\"javascript:x, ok.png 2x\">\n<img src=x onerror=y>\n</picture>",
	"```\"><script>alert(1)</script>\nx\n```", "```go onload=\"x\n</code></pre><script>1</script>\n```", "$</code><script>alert(1)</script>$", "x[^\"><script>1</script>]\n\n[^\"><script>1</script>]: <script>2</script>",
	"# <script>alert(1)</script>\n\n[TOC]", "# \"><img src=x onerror=y>\n\n[TOC]", "> [!NOTE\"><script>]\n> x", "<!--><script>alert(1)</script>-->", "<!-- --!><script>alert(1)</script> -->",
	"</main></body><script>x</script>", "<div>\n\n- a</div></div></main><script>\n\n</script>", "<table><tr><td onclick=x>a</td></tr></table>", "<table background=javascript:x><tr><td><script>1</script></td></tr></table>",
	"[[\"><script>x</script>]] ![[\"><script>x</script>]] [[a|<script>x</script>]]", "---\ntitle: </title><script>x</script>\n---\n", "<a id=\"x\" name=\"y\" href=\"wiki:a\">x</a> <img src=\"wiki:a\">",
	"<xmp><script>1</script></xmp>", "<plaintext><script>1</script>", "<select><option><script>1</script></select>", "<a href='x' href='javascript:1'>", "<p/onclick=x>", "<b <script>alert(1)</script>0</b>",
}

func TestExportHostile(t *testing.T) {
	options := []ExportOptions{{}, {Print: true}, {
		Title: "</title><script>x</script>", Name: "<script>", Lang: "\" onload=x",
		Image: func(string) ([]byte, bool) { return []byte("<svg onload=\"x\"><script>x</script></svg>"), true },
		Page:  func(name string) (string, bool) { return "javascript:" + name, true },
	}}
	for _, o := range options {
		for _, source := range hostile {
			t.Run(source, func(t *testing.T) {
				safePage(t, NewDocument(source).ExportHTML(o))
				safePage(t, NewMDXDocument(source).ExportHTML(o))
			})
		}
		// Together, where one leaves open what the next ends.
		safePage(t, NewDocument(strings.Join(hostile, "\n\n")).ExportHTML(o))
	}
}

func FuzzExportHTML(f *testing.F) {
	for _, source := range hostile {
		f.Add(source)
	}
	f.Fuzz(func(t *testing.T, source string) {
		if len(source) < 2000 {
			safePage(t, NewDocument(source).ExportHTML(ExportOptions{}))
			safePage(t, NewDocument(source).ExportHTML(ExportOptions{Print: true}))
		}
	})
}

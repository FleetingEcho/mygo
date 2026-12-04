package richtext

import (
	"strings"
	"testing"
)

// markdownEditsSample is a note written the way people write, not the way the
// editor exports it: every spelling in it is one the editor would write
// differently if it rewrote the block. The one exception is a bold link, which
// and italics are spelled as the export spells them ("[**x**](y)", not
// "**[x](y)**"; *x*, not _x_): the
// line that is edited is rewritten by the edit itself, in the export's way.
const markdownEditsSample = "# 学习计划 1.0\n" +
	"\n" +
	"> 现状：语言概念已学完（共 3 项，\n" +
	"> 第二行接着写），目标是 **补上差距**。\n" +
	"\n" +
	"---\n" +
	"\n" +
	"## 总体思路\n" +
	"\n" +
	"Phase 0  收尾   （1-2 天）\n" +
	"\n" +
	"```\n" +
	"Phase 0  收尾          把已开的坑填完\n" +
	"\n" +
	"Phase 1  生产化改造     （2-3 周）\n" +
	"```\n" +
	"\n" +
	"优先级：**Phase 1 价值最高**。它能用掉 `web_development_guide/` 里几乎所有\n" +
	"还没实践过的文档（auth / redis），\n" +
	"并且产出一个可以放进简历的项目。\n" +
	"\n" +
	"### 1.1 认证与授权（对应 `auth.md`）★\n" +
	"\n" +
	"- [x] Docker Compose 起 Postgres，替换 SQLite\n" +
	"- [ ] 重写 migrations（SERIAL/UUID、外键行为差异）\n" +
	"- [ ] 用上 Postgres 特有能力：`RETURNING`、`ILIKE` 或 FTS\n" +
	"  - [ ] Markdown 解析器单元测试（边界情况：标题变体）\n" +
	"  - [ ] `axum-test` 集成测试：搜索 / 分页 / 404\n" +
	"- [ ] 多阶段 Dockerfile（builder + `distroless`，镜像 < 100MB）\n" +
	"\n" +
	"### 1.2 迁移到 PostgreSQL\n" +
	"\n" +
	"| 列 | 说明 |\n" +
	"|:-:|------|\n" +
	"| `id` | 主键 #1 |\n" +
	"| a \\* b | 10.5 倍 |\n" +
	"\n" +
	"1. 第一步 &T 与 R&D\n" +
	"2. 第二步\n" +
	"   - 子项 a_b_c\n" +
	"\n" +
	"普通段落，含 [链接](https://example.com/a_b) 和 ![图](assets/x.png) 与 #标签 和 -5 度。\n" +
	"\n" +
	"新版文件夹：\n" +
	"\n" +
	"1. [**`basics/`**](main/src/basics) — 变量、控制流\n" +
	"2. [**`types/`**](main/src/types) + [**`base/`**](main/src/base) — 类型系统\n" +
	"\n" +
	"旧版文件夹（接着编号）：\n" +
	"\n" +
	"7. [**`learning/`**](main/src/learning) — 整理后的核心示例\n" +
	"8. 想看完整小项目时，进入 [`main/projects`](main/projects)。\n" +
	"\n" +
	"* 星号写的列表项\n" +
	"* 另一项，**加粗** 与 *斜体*\n" +
	"\n" +
	"| # | 文件 | 核心内容 |\n" +
	"| --- | --- | --- |\n" +
	"| 1 | `a.rs` | 基础 |\n" +
	"\n" +
	"```\n" +
	"main/\n" +
	"    │   └── background_jobs.md      后台任务\n" +
	"  ├── a.rs\n" +
	"```\n" +
	"\n" +
	"### 17. dashmap — 并发 HashMap\n" +
	"\n" +
	"### 字符串\n" +
	"```rust\n" +
	"String::new()                    // 空字符串\n" +
	"String::from(\"hello\")            // 从字面量构建\n" +
	"```\n" +
	"紧跟在代码块后面的一行，中间没有空行。\n" +
	"\n" +
	"最后一段，没有什么特别。\n"

// scanEditKinds are the ways of changing a document that the editor offers,
// each with what undoes it.
type scanEditKind struct {
	name string
	// structural kinds change how blocks are made, so they only run in a
	// block of one paragraph: a soft break and a blank line look the same in
	// the rich text, and undoing them cannot tell which the source had.
	structural bool
	do         func(d *Document, at int) (undo func())
}

func scanClip(d *Document, at, n int) int {
	if at >= d.Text().Len() {
		return at
	}
	_, to := d.Text().ParagraphRange(at)
	return min(at+n, to)
}

func scanPlain(d *Document, from, to int) bool {
	for i := from; i < to; i++ {
		if d.Text().AttributesAt(i) != (Attributes{}) {
			return false
		}
	}
	return true
}

func scanEditKinds() []scanEditKind {
	insert := func(s string) func(d *Document, at int) func() {
		return func(d *Document, at int) func() {
			n := len([]rune(s))
			d.Edit(func(e *Edit) { e.ReplaceString(at, at, s, Attributes{}) })
			d.SetSelection(at+n, at+n)
			return func() {
				d.Edit(func(e *Edit) { e.ReplaceString(at, at+n, "", Attributes{}) })
				d.SetSelection(at, at)
			}
		}
	}
	para := func(fn func(p *ParagraphStyle)) func(d *Document, at int) func() {
		return func(d *Document, at int) func() {
			if at >= d.Text().Len() {
				return nil
			}
			old := d.Text().ParagraphStyleAt(at)
			from, _ := d.Text().ParagraphRange(at)
			d.Edit(func(e *Edit) { e.FormatParagraphs(at, at, fn) })
			d.SetSelection(at, at)
			return func() {
				d.Edit(func(e *Edit) { e.FormatParagraphs(from, from, func(p *ParagraphStyle) { *p = old }) })
			}
		}
	}
	span := func(fn func(a *Attributes)) func(d *Document, at int) func() {
		return func(d *Document, at int) func() {
			end := scanClip(d, at, 4)
			if end <= at || !scanPlain(d, at, end) {
				return nil
			}
			d.Edit(func(e *Edit) { e.Format(at, end, fn) })
			d.SetSelection(at, end)
			return func() {
				d.Edit(func(e *Edit) { e.Format(at, end, func(a *Attributes) { *a = Attributes{} }) })
			}
		}
	}
	flipTask := func(d *Document, at int) func() {
		if d.Text().ParagraphStyleAt(at).List != Tasks {
			return nil
		}
		flip := func() {
			d.Edit(func(e *Edit) {
				e.FormatParagraphs(at, at, func(p *ParagraphStyle) { p.Checked = !p.Checked })
			})
		}
		flip()
		d.SetSelection(at, at)
		return flip
	}
	// A whole list of tasks ticked at once, as the user does.
	flipTasks := func(d *Document, at int) func() {
		text := d.Text()
		if text.ParagraphStyleAt(at).List == 0 {
			return nil
		}
		end := at
		for pos := at; pos < text.Len(); {
			from, to := text.ParagraphRange(pos)
			if text.ParagraphStyleAt(from).List == 0 {
				break
			}
			end = from
			pos = to + 1
		}
		flip := func() {
			d.Edit(func(e *Edit) {
				e.FormatParagraphs(at, end, func(p *ParagraphStyle) {
					if p.List == Tasks {
						p.Checked = !p.Checked
					}
				})
			})
		}
		flip()
		d.SetSelection(at, at)
		return flip
	}
	return []scanEditKind{
		{"type", false, insert("Z")},
		{"spaces", false, insert("   ")},
		{"word", false, insert("word")},
		{"punctuation", false, insert("1.3 < #x * -")},
		{"bold", false, span(func(a *Attributes) { a.Weight = 700 })},
		{"italic", false, span(func(a *Attributes) { a.Italic = true })},
		{"inline code", false, span(func(a *Attributes) { a.Code = true })},
		{"link", false, span(func(a *Attributes) { a.Link = "https://x.y" })},
		{"strikethrough", false, span(func(a *Attributes) { a.Strikethrough = true })},
		{"tick a task", false, flipTask},
		{"tick the tasks of a list", false, flipTasks},
		{"enter", true, insert("\n")},
		{"paste paragraphs", true, insert("one\ntwo\nthree")},
		{"heading", true, para(func(p *ParagraphStyle) { p.Heading = 3 })},
		{"quotation", true, para(func(p *ParagraphStyle) { p.Quote = true })},
		{"bullet", true, para(func(p *ParagraphStyle) { p.List = Bullets })},
	}
}

// Whatever is done to one place of a Markdown file in the visual editor, and
// then undone, leaves the file as it was: nothing else in it is rewritten, not
// the escapes of "1.3" or "x < 1", the compact table rows, the indentation of a
// list, the soft breaks of a paragraph or the blank lines between blocks. A
// rewrite of anything else would stay after the undo.
func TestMarkdownSourceEditsLeaveTheRestOfTheFileAsItWas(t *testing.T) {
	newSource := func() (*Document, *MarkdownSource) {
		doc := NewDocument(Text{})
		src, err := NewMarkdownSourceWithOptions(doc, nil, MarkdownSourceOptions{PreserveSoftBreaks: true})
		if err != nil {
			t.Fatal(err)
		}
		src.Raw().Set(markdownEditsSample)
		if _, err := src.Sync(); err != nil {
			t.Fatal(err)
		}
		return doc, src
	}
	probe, probeSrc := newSource()
	runes := []rune(probe.Text().String())
	var positions []int
	for i := range runes {
		// Every place next to a line break, where blocks meet, and one in
		// every few elsewhere.
		if i%3 == 0 || runes[i] == '\n' || i > 0 && runes[i-1] == '\n' || i+1 < len(runes) && runes[i+1] == '\n' {
			positions = append(positions, i)
		}
	}
	positions = append(positions, len(runes))
	// single is whether the block at a position is one paragraph.
	single := func(at int) bool {
		chunk, ok := probeSrc.lazy.MeasureChunkAt(at)
		if !ok {
			return false
		}
		fragment, ok := chunk.Metadata().(markdownSourceChunk)
		return ok && fragment.text.ParagraphCount() <= 1
	}
	rule := func(d *Document, at int) bool {
		return at < d.Text().Len() && d.Text().ParagraphStyleAt(at).Rule
	}
	want := strings.TrimRight(markdownEditsSample, "\n")
	total := 0
	for _, kind := range scanEditKinds() {
		failures := 0
		for _, at := range positions {
			if kind.structural && !single(at) {
				continue
			}
			doc, src := newSource()
			if rule(doc, at) || at > 0 && rule(doc, at-1) {
				continue // a rule has no text to edit
			}
			undo := kind.do(doc, at)
			if undo == nil {
				continue
			}
			_, err1 := src.Sync()
			undo()
			_, err2 := src.Sync()
			total++
			if got := strings.TrimRight(src.Raw().String(), "\n"); got != want || err1 != nil || err2 != nil {
				failures++
				if failures <= 2 {
					before, after := scanDiff(want, got)
					ctx := ""
					if at < len(runes) {
						ctx = string(runes[max(0, at-10):min(len(runes), at+10)])
					}
					t.Errorf("%s at %d near %q (errors %v, %v) left the file changed:\n  was %q\n  now %q", kind.name, at, ctx, err1, err2, before, after)
				}
			}
		}
		if failures > 2 {
			t.Errorf("%s: %d places in all left the file changed", kind.name, failures)
		}
	}
	if total < 1000 {
		t.Fatalf("only %d edits were tried: the test lost its coverage", total)
	}
}

func scanDiff(before, after string) (b, a []string) {
	x, y := strings.Split(before, "\n"), strings.Split(after, "\n")
	p := 0
	for p < len(x) && p < len(y) && x[p] == y[p] {
		p++
	}
	s := 0
	for s < len(x)-p && s < len(y)-p && x[len(x)-1-s] == y[len(y)-1-s] {
		s++
	}
	return x[p : len(x)-s], y[p : len(y)-s]
}

// A paragraph's text is escaped when Markdown would read it as something else,
// and only then: "1.3 Setup" and "R&D" are written as the author wrote them.
func TestMarkdownEscapesOnlyWhatWouldBeReadAsMarkup(t *testing.T) {
	for _, c := range []struct{ source, want string }{
		// Text that is only text, whatever it looks like.
		{"1.3 Setup", "1.3 Setup"},
		{"### 1.3 Setup", "### 1.3 Setup"},
		{"### 17. dashmap — HashMap", "### 17. dashmap — HashMap"},
		{"### \\# not a heading inside", "### # not a heading inside"},
		{"10.5 apples", "10.5 apples"},
		{"2024.5", "2024.5"},
		{"\\#tag", "#tag"},
		{"-5 degrees", "-5 degrees"},
		{"+1 vote", "+1 vote"},
		{"a < b and x<1", "a < b and x<1"},
		{"R&D and &T and AT&T", "R&D and &T and AT&T"},
		// What would be read as markup, and stays escaped.
		{"1\\. Step", "1\\. Step"},
		{"1\\) Step", "1\\) Step"},
		{"\\# Title", "\\# Title"},
		{"\\- item", "\\- item"},
		{"\\+ item", "\\+ item"},
		{"\\> quote", "\\> quote"},
		{"\\---", "\\---"},
		{"x &amp; y", "x & y"},
		{"x \\&amp; y", "x \\&amp; y"},
		{"\\<b>x", "\\<b>x"},
		{"\\<!-- x -->", "\\<!-- x -->"},
	} {
		if got := ParseMarkdown(c.source).Markdown(); got != c.want {
			t.Errorf("%q is written %q, want %q", c.source, got, c.want)
		}
		// And what is written reads back as the same text.
		back := ParseMarkdown(ParseMarkdown(c.source).Markdown())
		if back.String() != ParseMarkdown(c.source).String() {
			t.Errorf("%q does not read back: %q", c.source, back.String())
		}
	}
}

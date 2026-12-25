# Block editor：进度与接续指南

写于 2026-12-24。本地分支 `lazygitGo-development`，**只在本地提交，不推送**。
目标：把 `ui/mdeditor` + `ui/richtext`（示例 `examples/block-editor`）做得扎实、可靠、准确、快速。
提交信息末尾加 `Co-Authored-By: Claude Opus 5.6 <noreply@anthropic.com>`，遵守 `AGENTS.md`。

## 已完成并提交

| 提交 | 内容 |
|---|---|
| `b4be17598` | 文末空块存错；撤销恢复原写法；公式旁加粗；保存时不写光标处的空白；随机编辑测试；修好两个原本失败的测试 |
| `4c098310c` | `[[双链]]` 读写（`ui/richtext/wiki.go`，解析器 `ExtWikiLinks`） |
| `e55d8939b` | 补全菜单 `Options.Completers`、斜杠命令 `SlashItem.Action`、`、`/`／` 触发；示例的中文块名、拼音、日期、笔记、提及（`examples/block-editor/commands.go`） |
| `cd0a8e5c3` | 以上功能的文档 |

已跑：`ui/mdeditor`、`ui/richtext`、`ui/markdown`、示例的测试通过。
**未跑**：全平台构建、全仓库测试、程序体积、性能。

## 子代理（写本文时都在运行，未合并）

工作树在 `.claude/worktrees/agent-<id>`，分支 `worktree-agent-<id>`。
会话中断后代理可能停在半路，**改动可能还没提交，不要删工作树**。

| id | 任务 |
|---|---|
| `a650d2bda419ce8bf` | A：块层级、拖动改层级、Tab 缩进、大文档提速。起点是 `53bae38a9`，早于上面所有提交 |
| `aba08aff8f6b864c0` | C：文件粘贴/拖入全流程、去掉 8 张图上限、恢复阅读位置 |
| `ad99a2a2a405c8573` | D：表格按列排序、导出 HTML/PDF |
| `ad9e52e9be4937af6` | E：链接悬停预览、系统拼写检查 |

已通知 C、D、E：处理 `wiki:` 地址，并在自己的工作树里先合并本分支。

C 的要求（用户特别强调，文件从哪来、放到哪都要考虑清楚）：
- 来源：单个、多个、混合文件，文件夹，截图，文件管理器复制的文件，`.md`，音视频。
- 插入位置：拖放落在鼠标松开处，粘贴落在光标处；表格、代码块、列表、选区内都要合法；多个文件算一步撤销。
- 存放：已保存文档默认放 `assets`；已在文档文件夹内的只引用；外部文件询问复制还是链接并记住；未保存文档先暂存，首次保存时搬过去并改引用。
- 重名不覆盖；失败不留半个文件；复制时不卡界面；连续拖入要排队。

## 怎么继续

1. 查看每个工作树：
   `git -C .claude/worktrees/agent-<id> status --short` 和 `git -C .claude/worktrees/agent-<id> log --oneline -5`。
   没做完的，在该工作树里接着做，或让新会话按上表的任务继续。
2. 逐个检查 diff，再合并到 `lazygitGo-development`，每合并一个就跑
   `go test ./ui/mdeditor ./ui/richtext ./examples/block-editor`。先合并 A。
   易冲突：`options.go`、`messages.go`、`editor.go`、`slash.go`、`handles.go`、`document.go`、示例的 `main.go`。
3. 给示例补齐新界面文字的中文，更新 `docs/ui/markdown-editor-parity.md`。
4. 全部检查（命令见 `AGENTS.md`）：host/linux/windows 的 build 和 vet、`mygo_noinspector`、js/wasm vet、`go fix -diff`、`go test ./...`、`counter-native` 与 `hello` 的体积对比。
   `go fix -diff` 在 `ui/markdown/parser/lazy_tree_test.go` 和 `ui/richtext/extensions_test.go` 有输出，这两个文件本次没改过。
5. 最后单独测性能，不要同时跑别的。改动前的基线（Ryzen 9800X3D）：

   | 段落数 | 打一个字 | 移动一块 |
   |---|---|---|
   | 1 千 | 3.6 ms | 11 ms |
   | 1 万 | 28 ms | 116 ms |
   | 5 万 | 135 ms | 571 ms |

   打字约 77% 的时间花在 `indexStands`（`ui/mdeditor/stands.go`）。

暂不做：协作、数据库视图、多栏布局。

---

# Guide: adding `MarkdownEditor` to MyGo

A plan for a pure-Go, Tiptap-class Markdown editor in native UI, in three
looks from one engine: **Simple** (a toolbar over a page), **Notion-like**
(block handles, slash menu, outline rail) and **Agent** (a floating prompt
bar that edits the document, with changes to accept or reject).

Read [AGENTS.md](AGENTS.md) and [docs/architecture.md](docs/architecture.md)
("Native UI", "Rich text", "Adding a feature") first. Every rule there
applies: no cgo, apps pay only for what they use, main-thread callbacks,
tests that never depend on the clock.

## 1. Decision: build on `ui/richtext`, don't start over

`ui/richtext` already is the engine of a Tiptap-style editor, in pure Go
(15k lines, tests, accessibility, IME, clipboard, large documents):

| Tiptap piece | Already in MyGo |
|---|---|
| ProseMirror document, steps, undo | `richtext.Text` (persistent rope + paragraph sequence), `Document`, `Edit` |
| Marks: bold, italic, underline, strike, code, link, highlight | `Attributes` (`Weight`, `Italic`, `Underline`, `Strikethrough`, `Code`, `Link`, `Background`), `Tag` for app marks |
| Nodes: heading, lists, tasks, quote, code block, table, image | `ParagraphStyle`, `Attachment` |
| Markdown input rules (`# `, `- `, `**x**`) | built in (`NoMarkdown` turns them off) |
| Markdown / HTML in and out | `Text.Markdown`, `ParseMarkdown`, `HTML`, `ParseHTML`, `ParseRTF` |
| Text align | `ParagraphStyle.Align` |
| Toolbar state | `Document.Formatting()` + `Toggle*` methods |
| Slash/mention popups | `EditorOptions.OnKey` + `Document.CaretRect` |
| Block gutter alignment | `Document.VisibleParagraphs`, `ScrollBy`, `EditorOptions.Space` / `HideMarker` |
| Stable block identity (for agents, comments) | `ParagraphStyle.ID`, `IdentifyParagraphs` |

So the new package is a **shell around richtext**: toolbar, bubble menu,
slash menu, block handles, outline, agent bar, themes. It does not fork the
text model. Gaps in the model go into `ui/richtext` itself (section 4).

**Package:** `ui/mdeditor` (`import "github.com/egoist/mygo/ui/mdeditor"`).
Opt-in, imported by apps that want it, so `counter-native` and `hello` do
not grow. Core `ui` and `richtext` must not import it.

## 2. Public API (design it first, as step 1 of "Adding a feature")

Go-first, no string channels, zero values that work:

```go
doc := mdeditor.NewDocument("# Hello\n")       // wraps richtext.Document; Markdown in/out
ed  := mdeditor.Editor(c, doc, mdeditor.Options{
	Preset: mdeditor.Notion,                   // Simple (default) | Notion | Agent
})
if ed.Changed() { app.save(doc.Markdown()) }
```

```go
type Options struct {
	Preset   Preset            // Simple, Notion, Agent
	Toolbar  *Toolbar          // nil = preset's; Toolbar{} = none
	Bubble   bool              // floating format bar over a selection
	Slash    []SlashItem       // nil = default blocks; empty = off
	Handles  bool              // + and drag handle left of each block
	Outline  bool              // right-hand heading rail
	Agent    Agent             // nil = no prompt bar
	Theme    *Theme            // wraps richtext.Theme + chrome colors
	Width    float32           // reading column, default 720 DIPs
	ReadOnly bool
	Label, Placeholder string
}
```

Rules for the API:
- `Document` exposes `Markdown()`, `SetMarkdown(s)`, `Rich() *richtext.Document`
  (escape hatch), and the commands (`ToggleBold`, `SetHeading`, `Undo`, …)
  by embedding or forwarding. Safe from any goroutine, like richtext's.
- Split raw/visual editors use `NewBinding`, `RawEditor` and `Synchronize`:
  both controls remain composable and share exact, incremental edits through
  `ui.TextBuffer` and richtext's `MarkdownSource`, rather than reparsing and
  overwriting the whole document on each keystroke.
- Every piece (toolbar, bubble, slash menu, handles, agent bar) is also an
  exported builder (`mdeditor.Toolbar(c, doc)`) so apps compose their own
  layout, as `ui/editor` exposes `FindBar`.
- Presets are just option bundles, not separate code paths.

## 3. The three looks, and what each needs

### 3.1 Simple (Tiptap "Simple Editor", image 1)
- Top toolbar, one row, groups separated by thin dividers: undo/redo ·
  heading menu · list menu · blockquote · code block · bold, italic,
  strike, code, underline, highlight, link · superscript, subscript · align
  left/center/right/justify · image "Add".
- Page: dark/light, centered column, large left bar on quotes, headings
  bold, links in accent, highlight as a tinted background.
- Build with `ui/toolbar.go` (has overflow), `ui.Button(...).KeepFocus()`
  (keeps typing in the editor), `PopoverMenu` for heading/list menus, the
  `history-buttons` pattern for undo/redo, `Document.Formatting()` for the
  pressed state.

### 3.2 Notion-like (image 2)
- **Block handles:** `+` (insert below, opens slash menu) and a drag grip,
  shown on hover at the left of a block. Position from
  `Document.VisibleParagraphs` (top/height per paragraph). A block is a
  paragraph, or a run of paragraphs (list, table, code block, quote);
  group them by style in one helper (`blocks.go`).
- **Drag to reorder:** use `ui` drag and drop (`docs/ui/drag-drop.md`),
  show the drop line with `EditorOptions.Space` (the notes/timeline
  examples do the same), move with one `Document.Edit` so it is one undo
  step, and autoscroll with `Document.ScrollBy` (documented pattern).
- **Slash menu:** typing `/` at a paragraph start or after a space opens a
  list at `CaretRect`; `OnKey` takes ↑ ↓ Enter Esc; filter as you type.
  Items: text, headings 1–3, bullet, numbered, task, quote, code, table,
  divider, image, callout.
- **Callout** (the pink "Invite your colleagues" box): a quote with an
  emoji/kind. The Markdown view already knows GitHub alerts
  (`ui/markdown/alert_icons.go`); reuse the syntax (`> [!NOTE]`) for
  round-tripping, and draw the box with `Space` + a painter behind the
  paragraphs (section 4).
- **Code block** as a rounded dark card with the language label; the
  `Spans` hook colors it using the tokenizers of `ui/editor`
  (`lexers.go`), imported only by this package.
- **Outline rail:** the small ticks at the right edge are headings.
  `ui/outline.go` exists; feed it the headings from `Text.Paragraphs()`,
  highlight the one nearest `VisibleParagraphs[0]`, click →
  `ScrollToParagraph`.
- Empty-state hint "Start writing…" via `Placeholder`.

### 3.3 Agent editor (Tiptap AI Toolkit, image 3)
- **Floating prompt bar** at the bottom center ("Ask about this document
  or request a change…"), a send button, a drag pill under it. Opens
  prefilled with the selection as scope.
- **Model-agnostic:** one interface, no SDK in this package:

  ```go
  type Agent interface {
      // Edit streams proposed edits for an instruction, scoped to a
      // selection or the whole document. Called off the main thread.
      Edit(ctx context.Context, req Request, out chan<- Proposal) error
  }
  type Request struct { Instruction, Markdown string; Scope []string /* paragraph IDs */ }
  type Proposal struct { ParagraphID string; NewMarkdown string; Done bool }
  ```

  Ship adapters as separate plugins (`plugins/mdeditor-claude`, …) so the
  editor stays dependency-free.
- **Scoped, structure-preserving edits:** name paragraphs with
  `IdentifyParagraphs`, send the Markdown with IDs, get proposals keyed by
  ID. Never replace the whole document; apply per paragraph.
- **Review, not apply:** proposals do not touch the text. Show them as
  inline changes (deleted text struck through on a red tint, inserted text
  on a green one) using a `Tag` mark plus `TagStyle`, or an overlay model
  like `ui/editor`'s diff blocks. Per change: Accept / Reject; also Accept
  all / Reject all. Accept = one `Document.Edit` (one undo step).
- Stream with `Window.Update` from the goroutine so frames come; cancel on
  Esc. Disable editing of the paragraphs under review.
- Security: model output goes through `ParseMarkdown`, which already
  filters raw tags; keep it that way and open links only via
  `ui.SafeToOpen`.

## 3.4 UX parity with Tiptap (the acceptance bar)

"Looks the same" is not enough: the behavior must match. The reference is
Tiptap's three templates (Simple Editor, Notion-like, AI Toolkit demo),
run in a browser next to the MyGo example. Parity means every item below
behaves the same; a difference is a bug unless listed under "Known
deviations" at the end of this section.

**How to verify (do this in phase 2, before writing more code):**
1. Run each Tiptap template locally and record, per feature, the exact
   trigger, result, focus afterwards, and undo behavior (one short screen
   recording or a table row per feature).
2. Turn the table into `docs/ui/markdown-editor-parity.md`, one row per
   feature, with a status column. Rows that cannot be checked from the
   recordings are marked "unverified", not guessed.
3. Capture reference screenshots at fixed sizes (light and dark) and
   compare with MyGo's through `ui.Tester` golden images; set a pixel
   tolerance for font rendering differences.

**Simple Editor checklist**
- Toolbar order, grouping and dividers as in image 1; icons the same
  family (Lucide-style strokes, 16 px); disabled undo/redo when the
  history is empty; tooltips with shortcuts.
- Active state on buttons follows the selection (bold shows on while the
  caret is in bold); mixed selections show off.
- Heading and list dropdowns with the checkmark on the current item;
  clicking an item keeps the editor focused and the selection intact.
- Link button opens a popover with a URL field, Enter applies, Esc
  closes, a link under the caret shows open / edit / remove.
- Image "Add" inserts an image (picker, then upload callback), with the
  node selected, resizable, and caption-less as in Tiptap.
- Toolbar collapses to a compact form on narrow windows (mobile layout),
  as Tiptap's does.
- Keyboard shortcuts identical to Tiptap's StarterKit (Mod-B/I/U,
  Mod-Shift-S strike, Mod-E code, Mod-Shift-7/8/9 lists and quote,
  Mod-Alt-1..6 headings, Mod-Alt-C code block, Mod-Z / Mod-Shift-Z /
  Mod-Y). Where richtext's own keys differ today (its table in
  docs/ui/rich-text-editor.md follows word processors), the editor's
  keymap overrides them in `ui/mdeditor` only.
- Markdown input rules as StarterKit: `# `..`###### `, `- `/`* `/`+ `,
  `1. `, `> `, ```` ``` ````, `---`, `**x**`, `*x*`, `~~x~~`, `` `x` ``,
  `==x==` highlight; Backspace right after a rule undoes it.
- Typography input rules (smart quotes, `->`, `(c)`, `...`) as Tiptap's
  Typography extension, if the template enables it (check).
- Placeholder, focus ring, selection color, caret color and a visible
  gap cursor around blocks the caret cannot enter, like images and rules.

**Notion-like checklist**
- Hover handle (`+`, grip) appears per top-level block and per list item,
  fades in and out like Tiptap's drag handle; clicking the grip opens the
  block menu (turn into, duplicate, delete, color, copy link).
- `+` inserts an empty block below and opens the slash menu there.
- Slash menu: grouped items with icons and descriptions, fuzzy filter,
  closes on no match after a space, keeps the typed `/query` text until
  chosen, then removes it in one undo step with the new block.
- Drag preview and drop indicator as Tiptap's; drop between, into and
  out of lists and quotes.
- Bubble menu over a selection: turn-into dropdown, formats, link, color
  / highlight, AI button if the template has one; hides while dragging
  the selection and on code blocks.
- Callout, toggle list, columns and mentions only if the template has
  them (check; do not add what is not there).
- Outline rail with heading ticks, hover expands to a titled list.
- Theme toggle button top right and collaboration avatars: the toggle
  is in scope, collaboration is not (see section 9).

**AI Toolkit checklist**
- Prompt bar docked at the bottom, expands to show scope (selection
  chip), streams, shows Stop while running, and Accept / Reject when
  done; keyboard: Enter sends, Shift-Enter newline, Esc cancels.
- Changes shown inline in the text as Tiptap's review (insertions,
  deletions, replaced runs), navigable with next / previous, with
  Accept / Reject per change and for all.
- The text stays editable outside the changes while an agent works.
- Zoom control (- 100% +) in the Simple toolbar as in image 3, scaling
  the page width and font together.

**Known deviations** (the only allowed ones; add rows with the reason):

| Deviation | Why |
|---|---|
| Collaboration cursors and sharing link | needs a server and a CRDT, out of scope |
| Tiptap Cloud features (comments, versions, import/export services) | hosted products |
| Fonts rasterized by each OS instead of the browser | native text rendering |
| Selection/drag handles on touch use long-press | no hover on phones |

> I wrote the checklists from what the three screenshots and Tiptap's
> public templates show. Treat them as a starting point: step 1 above
> corrects them against the real templates before any are built.

## 4. Changes needed in `ui/richtext` (the model gaps)

Do these first, each a small PR with its own tests; none may change apps
that don't use them.

1. **Superscript / subscript** attributes (`Attributes.Script`: none,
   super, sub). Layout shifts the baseline and scales to ~0.75 em
   (`paint.go`, `view.go`). JSON, `HTML` (`<sup>`, `<sub>`, and parse),
   `Markdown` (write as `<sup>/<sub>`), clipboard, accessibility runs.
2. **Highlight** as a first-class toggle (`ToggleHighlight`), reading and
   writing `<mark>`; it maps onto `Background` today, so this is mostly
   commands plus HTML/Markdown.
3. **Justify** alignment (`ui.Align` has none; check `ShapeRichTextWith`).
4. **Horizontal rule** paragraph kind (`---`), drawn as a line, with the
   `---` input rule.
5. **Selection rectangle** API (`Document.SelectionRects()`), the
   counterpart of `CaretRect`, to place the bubble menu above the
   selection.
6. **Block backgrounds** for callouts and code cards: either a paragraph
   style `Callout string` (kind/emoji) drawn by the editor, or a hook to
   paint behind a paragraph range. Prefer the first: it round-trips as an
   alert in Markdown.
7. **Images as blocks** with width and alignment, loaded from a URL or a
   file through an app callback (`Attachment` is inline today).

Record each in `docs/ui/rich-text-editor.md` and the architecture guide.

## 5. Platform rules

- Pure `ui` + `richtext`: no new `internal/platform` methods are expected,
  so no per-backend work. If one appears (e.g. a native file picker for
  images), follow "Adding a feature" and implement it in `darwin`,
  `linux`, `windows`, `web`, `mobile`, `fake`, `unsupported`.
- It must also compile and run for `GOOS=js GOARCH=wasm` and phones:
  hover-only UI (handles) needs a touch alternative (long-press to drag,
  a `+` always visible on the focused block).
- Threading: builders run on the main thread; the agent goroutine only
  sends proposals through a channel drained in the view, then calls
  `Window.Update`.
- Callbacks: no per-editor purego callbacks. Nothing here needs them.
- No `reflect` `Method`/`MethodByName` anywhere reachable from apps that
  don't use the editor.

## 6. Phases

1. **Model** — section 4, items 1–5. Exit: tests for round-trips (JSON,
   HTML, Markdown), layout, and `SelectionRects`.
2. **Parity table first, then skeleton** — record the Tiptap templates
   and write `docs/ui/markdown-editor-parity.md` (section 3.4), then
   `ui/mdeditor` with `Document`, `Editor`, the Simple toolbar, the
   Tiptap keymap and theme (light and dark). Exit: every Simple row of
   the table passes; golden screenshots match image 1 within tolerance.
3. **Notion** — slash menu, bubble menu, handles and drag, outline,
   callout, code card (items 6–7 of section 4). Exit: image 2 reproduced
   in the example; drag-reorder is one undo step.
4. **Agent** — interface, proposal overlay, accept/reject, prompt bar,
   cancel. Exit: a fake `Agent` in tests drives the full flow; a real
   adapter lives in a plugin.
5. **Polish** — accessibility (toolbar roles, the slash list as a
   listbox, announcements for proposals), keyboard map (document it like
   richtext's table), docs, size and performance measurement.

Keep each phase one reviewable PR (or a short stack).

## 7. Testing

- Unit: `ui.Tester` view tests, advancing its clock instead of sleeping;
  `internal/fake` where a backend is involved.
- Golden/round-trip: Markdown → Document → Markdown for every block kind
  and mark, including the new ones.
- Agent: a scripted fake `Agent`; assert proposals never change the text
  until accepted, accept/reject are single undo steps, cancel leaves the
  document untouched. Wait with `internal/wait`, never with timeouts.
- GUI: `internal/e2e` only for behavior that depends on the toolkit
  (IME, drag across windows).
- Benchmarks: typing in a 100k-paragraph document must stay as cheap as in
  1k (`BenchmarkTypeFrame` pattern); the handles and outline must read
  only visible paragraphs.

## 8. Before you merge (from AGENTS.md)

```sh
go build ./... && GOOS=linux go build ./... && GOOS=windows go build ./...
go vet ./... && GOOS=linux go vet ./... && GOOS=windows go vet ./...
go vet -tags mygo_noinspector ./...
GOOS=js GOARCH=wasm go vet $(GOOS=js GOARCH=wasm go list ./... | grep -v /cmd/mygo)
go test ./...
# size: measure before and after; the two apps must not grow
go build -trimpath -tags mygo_noinspector -ldflags "-s -w -X github.com/egoist/mygo.production=1" -o /tmp/counter-native ./examples/counter-native
```

Also: add `docs/ui/markdown-editor.md` (and link it from `docs/ui/README.md`
and the architecture's "Native UI" list), an `examples/block-editor`
with the three presets, and explain any size growth of apps that don't use
it in the PR.

## 9. Open questions for you

- **Name/location:** `ui/mdeditor` as proposed, or `ui/markdowneditor`?
- **Source of truth:** Markdown string (simple, lossy for align/colors) or
  the richtext JSON (lossless)? Proposed: JSON in memory and on disk,
  Markdown for import/export and for the agent.
- **Collaboration** (Notion's live cursors): out of scope here. The flat
  paragraph model leaves room for a CRDT; decide later.
- **Which agent backends** to ship adapters for first.

# Markdown editor parity

This is the behavioral acceptance and implementation-status matrix for
`ui/mdeditor`. It records the current public Tiptap references before the MyGo
presets were built, then marks what MyGo implements and tests. **Unverified**
means a reference behavior was not established and has not been guessed.
“Implemented” describes MyGo behavior, not proof of interaction parity with an
unverified row.

Reference snapshot: 2026-12-02. Evidence labels:

- **S** — current first-party source, inspected.
- **JS** — deployed first-party JavaScript, inspected (not clean source).
- **R** — exercised in the current public demo.
- **D** — official documentation only.
- **U** — unverified reference behavior.

The Simple registry was installed with `@tiptap/cli` 3.21.2 and Tiptap 3.35.1.
Simple and Notion-like automation did not produce reliable interactive
observations. The public AI Toolkit page was exercised in a fresh headless
Chromium profile. The supplied reference images guide composition, not behavior.

MyGo verification lives in `ui/richtext/extensions_test.go`, and in
`ui/mdeditor/{editor,slash,blocks,syntax,agent_session,agent_ui}_test.go`; it
uses `ui.Tester`, round trips and deterministic fake agents, never sleeps.

## Simple Editor

| Feature | Verified Tiptap target | MyGo state on 2026-12-02 |
|---|---|---|
| Toolbar order | History; headings/lists/quote/code; marks; scripts; alignment; image Add; search/theme | Base groups implemented. Search is open; image/theme actions use native controls |
| Icons/dividers | 16 px template SVGs and dividers; not uniformly Lucide | Native compact controls, textual symbols and dividers. Exact SVG family is a visual deviation |
| Disabled history | Undo/redo disabled when commands cannot run; refocus editor | Implemented and tested through toolbar/undo/redo |
| Tooltips | Text tooltips; shortcut badges normally off | Accessible tooltips implemented; MyGo includes shortcut text, a native-content deviation |
| Active/mixed marks | Stored mark at caret, whole-range mark coverage; mixed bold+plain off | Implemented with richtext tri-state; mixed shows off, tested |
| Heading menu | H1–H4, active item toggles body, textblock-end focus (S) | H0–H4 implemented with active marks; selection-preserving native command is a documented deviation |
| List menu | Bullet, ordered, task; active kind unwraps (S) | Implemented for those three kinds |
| Quote/code block | Toggle and focus textblock end (S) | Implemented and shortcut-tested |
| Mark keys | Mod-B/I/U, Mod-Shift-S, Mod-E, Mod-Shift-H | Implemented and tester-covered; highlight is one canonical toggle |
| Script keys | Mod-. superscript, Mod-, subscript | Implemented; model, baseline, codecs and shortcuts tested |
| List keys | Mod-Shift-7/8/9 ordered/bullet/task | Implemented and task shortcut tested |
| Quote key | Mod-Shift-B, not Mod-Shift-9 | Corrected key implemented and tested |
| Block/alignment keys | Mod-Alt-0…6/C; Mod-Shift-L/E/R/J align | Implemented; richtext already owns headings, mdeditor adds code block and alignment |
| Highlight popover | Green/Blue/Red/Purple/Yellow palette plus Remove | Canonical/custom highlight model plus Default/Gray/Brown/Orange/Yellow/Green/Blue/Purple/Pink/Red text and background palettes implemented and menu-tested |
| Link popover | Apply/Open/Remove; Enter applies; URL insertion on caret outside links | Implemented with native focus handling and `ui.SafeToOpen`; provider-specific browser autofocus not claimed |
| Link dismissal | Escape makes no edit; exact final Radix focus U | Escape/Apply/Remove implemented as native popover behavior, no edit |
| Image Add | Inserts upload block, then click/Enter opens picker, max 3×5 MB (S) | Native file-picker upload implemented in the example, with worker decode and undoable attachment-block insertion; exact drop-zone and file limits are app policy |
| Image completion | Ordinary image, no caption or resize handles (S) | Attachment-only block with size/alignment; the separate Notion inspector adds native resize/Replace/Delete, not a claim about Simple |
| Search and replace | Mod-F fixed panel with count/navigation/match options and replacements (S) | **Open**; not present in the original guide’s toolbar inventory |
| Responsive toolbar | <768 mobile replacement panes; ≤480 bottom/sticky horizontal bar (S) | Native toolbar overflow implemented; template-specific bottom/mobile replacement panes remain open |
| Horizontal rule | Custom HR node; no toolbar HR button | Model, input, painting, HTML/Markdown/JSON and undo are tested. Available through slash, not an extra toolbar button |
| Placeholder | No visible Placeholder extension in Simple | Simple has no default placeholder; explicit app placeholders work |
| Focus/selection | Blur preserves selection decoration; no editor outline (S) | Richtext focus/selection remains native; exact blur appearance is open |
| Gap cursor | ProseMirror Gapcursor around non-text blocks | Ordinary attachment/text selection works; a separate gap-cursor node mode is open |
| Undo/redo | Mod-Z/Shift-Z/Y; normal history | Preserved through richtext, including commands, images, block moves and agent acceptance |
| Hard break/tasks | Shift-Enter hard break; task Enter/Tab nesting | Richtext owns equivalent input behavior; no mdeditor-specific divergence added |
| Block input rules | Headings, N-start ordered lists, bullets, tasks, quote, code fences with language, HR alternatives | Existing headings/bullets/tasks/quote/rules and `---` work; N-start numbering, `~~~`, language-form input and HR alternatives are open |
| Inline input rules | Bold, italic, strike, code, `==highlight==`; Markdown-link conversion disabled | Implemented through richtext input rules and highlight tests |
| Undo an input rule | Immediate Backspace restores matched literal source (S) | **Open**; current Backspace unstyles rather than restoring every literal prefix |
| Typography | Curly quotes, dashes, arrows, symbols, fractions, multiplication and unicode powers (S) | **Open**; not enabled in mdeditor |
| Theme toggle | Trailing light/dark control (S) | Implemented through scoped native themes |

## Notion-like editor

Clean template source is subscription-gated. Reference focus and undo details
remain U in most rows.

| Feature | Established target | MyGo state |
|---|---|---|
| Hover handles | Drag-handle reordering documented | Equal-size first-line plus/grip controls in the left gutter. Open menus stay latched to their originating block across hover changes. Exact fade/timing granularity remains open |
| Grip menu | Color/Turn Into/Reset/duplicate/clipboard/anchor/Ask AI/delete (JS) | Nested Color and Turn Into, Reset, duplicate, clipboard, anchor, backend-enabled Ask AI and Delete implemented and menu-tested |
| Plus insertion | Slash trigger exists; exact behavior U | Opens the block menu and inserts below after an option is chosen; tested |
| Slash blocks | Headings, lists, tables, divider and math documented | Text, headings 1–3, lists, task, quote, code, table, divider, image and callout implemented. Math is open |
| Slash item rendering | Badge/icon and title (JS); grouping/descriptions U | Native options include titles, descriptions, search keywords and accessible positions; visual grouping/badge styling differs |
| Slash filtering | Fuzzy/no-match/query lifetime/focus/undo U | Prefix/subsequence filtering, query preservation, arrows, Enter, click, Escape and one-step conversion are tester-covered |
| Drag result | Reordering documented; nesting behavior U | Grip-to-gap pointer drag, drop line and autoscroll tested below and above with undo. Guttering no longer loses hover identity before drag. Nesting/list/quote semantics remain open |
| Selection bubble | Marks, colors, links, alignment and writing assistance documented | Turn-into, core marks, text/background palettes and link implemented; hidden while pressed/code block. Template-specific writing-assistance controls are open |
| Callout/toggles/columns | Not established by public component list | Callout included as the supplied-image/GitHub-alert design; toggles and columns not added speculatively |
| Mentions/emoji/AI | Menus documented; interactions U | Not added as unverified parity claims. The agent preset supplies a separate model-agnostic workflow |
| Table of contents | `toc-node` and heading navigation exist; tick rail U | Fixed heading rail follows scroll position. Hover opens the indexed full outline, and titles jump to their sections |
| Theme | Light/dark documented | Scoped light/dark toggle works |
| Collaboration | Participants/carets/avatars documented | Out of scope |
| Top toolbar | Undo/redo and adaptive layout documented | Minimal history/theme top bar implemented; adaptive overflow belongs to native toolbar |

## AI Toolkit page

These reference rows describe the actual public page demo, not separate open
AI demos.

| Feature | Runtime-verified target | MyGo state |
|---|---|---|
| Bottom dock | Centered bottom prompt, focus and examples (R) | Bottom prompt dock implemented; examples popover is open |
| Example instructions | Eight named page examples (R) | Applications supply instructions; built-in example list is open |
| Selection scope | Highlight retained, no scope chip (R) | Selection-scoped request built from stable IDs; no chip; avoids accidental whole-document disclosure |
| Enter | Submit and Stop while running (R) | Implemented through `TextArea.OnTextKey`, tested end-to-end |
| Shift-Enter | Newline without submit (R) | Preserved by the native text area |
| Stop | Abort with no suggestion/edit/undo (R) | Context cancellation, stale-generation isolation and untouched document tested |
| Escape while running | Does not cancel (R) | Deliberately does not cancel; corrected from `guide.md` |
| Escape while idle | Closes examples, not the expanded textarea (R) | No stacked example popup to dismiss; native prompt behavior retained |
| Replacement review | Struck original, green proposed paragraph, Accept/Reject/Close (R) | Implemented without changing source until acceptance; per-change controls and accessible insertion panels tested |
| Editing outside proposal | Outside paragraph remains editable and preserves its edit (R) | Per-target lock and per-paragraph conflict model tested, including outside edits |
| Accept | Proposed text retained; one Undo restores original, Redo reapplies (R) | One `Document.Edit` and undo/redo tested |
| Reject | Original retained; no text undo step (R) | Review-state-only removal tested |
| Per-change/all/navigation | Single-change controls R; multi/all U | Current, accept/reject-all, previous/next and close implemented and unit-tested as MyGo behavior, not claimed reference absence |
| Zoom | Minus/100%/plus controls R; scaling effect U | Native zoom controls implemented; exact CSS page behavior is not claimed |
| Streaming | Thinking/Reading states R; token cadence U | Generation-safe streaming/drain is tested; provider-specific named phase text is open |
| AI toolbar order | Simplified history/zoom/heading/list/marks/alignment/table order (R) | Shared full toolbar plus zoom; the exact simplified AI inventory is a deviation |
| Public demo credentials | `/api/chat` worked for anonymous demo (R) | No credential required by local example; real adapter uses an app-provided key |

## Known native/platform deviations

| Deviation | Why |
|---|---|
| Collaboration cursors and sharing link | Needs a server and CRDT; out of scope |
| Tiptap Cloud comments, versions and hosted import/export | Hosted products |
| OS-native font rasterization | Native text engines, not a browser |
| Touch selection/drag handles use focused blocks/long-press conventions | No hover on phones |
| Browser accessibility tree | Native UI does not currently expose one under WebAssembly |
| Browser image picker | No native file dialog under WebAssembly; app callback/drop policy |
| Stop, not Escape, cancels the running AI request | Runtime-verified public page behavior |
| Heading/list commands preserve selection | MyGo's deliberate richtext command semantics |
| Inspector resize handles are a separate Notion-like feature | Current Simple source sets `resize:false`; the supplied Notion inspector includes them |
| Native toolbar/content controls | Accessible native controls rather than DOM replicas; detailed SVG, fade and mobile-layout parity is not claimed |

## Sources

- [Simple Editor documentation](https://tiptap.dev/docs/ui-components/templates/simple-editor) and [public preview](https://template.tiptap.dev/preview/templates/simple).
- Current registry `src/components/tiptap-templates/simple/simple-editor.tsx` and its controls; Tiptap 3.35.1 `packages/core` and extension sources.
- [Notion-like documentation](https://tiptap.dev/docs/ui-components/templates/notion-like-editor) and [public preview](https://template.tiptap.dev/preview/templates/notion-like).
- Notion deployed chunks [`3bx0xiecj70hl.js`](https://template.tiptap.dev/_next/static/immutable/chunks/3bx0xiecj70hl.js) and [`0kv0q8-e6giq_.js`](https://template.tiptap.dev/_next/static/immutable/chunks/0kv0q8-e6giq_.js).
- [AI Toolkit live-demo guide](https://tiptap.dev/docs/ai/ai-toolkit/client/advanced-guides/live-demo) and [public page demo](https://template.tiptap.dev/page-ai-toolkit).

Exact golden-pixel parity is **not certified**. Before closing remaining U rows,
run the deployed Simple and Notion-like editors interactively, record focus and
undo explicitly, capture fixed-size light/dark screenshots, and compare those
with deterministic `ui.Tester` images using a stated `ui/golden.Tolerance`.
Font-only raster differences may use tolerance; behavior and layout differences
may not.

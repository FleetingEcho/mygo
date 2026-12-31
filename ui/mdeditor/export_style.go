package mdeditor

// exportStyle is the style sheet of exported pages.
const exportStyle = `:root {
  color-scheme: light dark;
  --text: #18181b; --muted: #71717a; --background: #ffffff; --surface: #f4f4f5; --border: #d9d9de; --accent: #2563eb;
}
@media screen and (prefers-color-scheme: dark) {
  :root {
    --text: #f4f4f5; --muted: #a1a1aa; --background: #18181b; --surface: #27272a; --border: #3f3f46; --accent: #60a5fa;
    --mermaid-text: #f4f4f5; --mermaid-muted: #a1a1aa; --mermaid-line: #a1a1aa; --mermaid-border: #60a5fa;
    --mermaid-fill: #27272a; --mermaid-panel: rgba(63,63,70,.35); --mermaid-background: #18181b;
  }
}
* { box-sizing: border-box; }
body { margin: 0; color: var(--text); background: var(--background); font: 16px/1.65 system-ui, -apple-system, "Segoe UI", "Microsoft YaHei", "PingFang SC", "Noto Sans CJK SC", sans-serif; overflow-wrap: break-word; }
main { max-width: 760px; margin: 0 auto; padding: 48px 24px; }
h1, h2, h3, h4, h5, h6 { line-height: 1.3; margin: 1.6em 0 .6em; }
h1 { font-size: 2em; } h2 { font-size: 1.5em; } h3 { font-size: 1.25em; } h4, h5, h6 { font-size: 1em; }
main > :first-child { margin-top: 0; }
p, ul, ol, blockquote, pre, figure, .table, .contents { margin: 0 0 1em; }
li > ul, li > ol { margin-bottom: 0; }
a { color: var(--accent); }
img, video { max-width: 100%; }
img:not([style]) { height: auto; }
hr { border: 0; border-top: 1px solid var(--border); margin: 2em 0; }
blockquote { padding: 0 0 0 1em; border-left: 3px solid var(--border); color: var(--muted); }
blockquote > :last-child, li > p:last-child { margin-bottom: 0; }
.callout { --kind: #0969da; padding: .75em 1em; border-left-color: var(--kind); background: var(--surface); color: inherit; }
.callout-title { margin: 0 0 .25em; font-weight: 600; color: var(--kind); }
.tip, .success { --kind: #1a7f37; } .important { --kind: #8250df; } .warning { --kind: #9a6700; } .caution, .danger { --kind: #d1242f; }
@media screen and (prefers-color-scheme: dark) {
  .callout { --kind: #4493f8; }
  .tip, .success { --kind: #3fb950; } .important { --kind: #ab7df8; } .warning { --kind: #d29922; } .caution, .danger { --kind: #f85149; }
}
code, kbd, samp, pre { font-family: ui-monospace, "Cascadia Mono", Consolas, Menlo, monospace; font-size: .9em; }
code, kbd { padding: .1em .35em; border-radius: 4px; background: var(--surface); }
pre { padding: 1em; overflow-x: auto; border-radius: 6px; background: var(--surface); line-height: 1.5; }
pre code { padding: 0; background: none; font-size: 1em; }
.math { white-space: pre-wrap; font-style: italic; }
.math.display { display: block; padding: .75em 1em; text-align: center; }
mark { color: #18181b; }
.table { overflow-x: auto; }
table { border-collapse: collapse; }
th, td { padding: .4em .75em; border: 1px solid var(--border); vertical-align: top; }
th { background: var(--surface); text-align: left; }
.tasks { list-style: none; padding-left: .4em; }
.contents ul { list-style: none; padding: 0; }
.level-2 { padding-left: 1.5em; } .level-3 { padding-left: 3em; } .level-4 { padding-left: 4.5em; } .level-5 { padding-left: 6em; } .level-6 { padding-left: 7.5em; }
.diagram svg { display: block; max-width: 100%; height: auto; margin: 0 auto; }
.footnotes { margin-top: 3em; padding-top: 1em; border-top: 1px solid var(--border); font-size: .9em; }
.missing { padding: .1em .4em; border: 1px solid var(--border); border-radius: 4px; color: var(--muted); }
@media print {
  body { font-size: 11pt; }
  main { max-width: none; padding: 0; }
  h1, h2, h3, h4, h5, h6 { break-after: avoid; }
  img, svg, tr, figure, .callout-title { break-inside: avoid; }
  thead { display: table-header-group; }
  pre { white-space: pre-wrap; }
  .table { overflow: visible; }
  p, li { orphans: 2; widows: 2; }
}
`

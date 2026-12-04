// Markdown-editor demonstrates ui/mdeditor's Simple and Notion presets over
// one pure-Go richtext engine.
//
//	go run ./examples/markdown-editor
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
)

type app struct {
	preset     int
	split      bool
	splitWidth float32
	docs       [2]*mdeditor.Document
	bindings   [2]*mdeditor.Binding
	images     *imageStore
	folder     string    // the document's folder, where dropped images are copied
	settingsOf [2]string // the folder whose settings each document has
	files      [2]string // the Markdown file each document was opened from
	opened     chan openedFile
	opening    bool   // a dropped file is being read or asked about
	locale     string // the window's language
	// confirm asks the user, off the UI thread, before a file replaces a
	// document. Nil replaces without asking.
	confirm  func(mygo.MessageOptions) (bool, error)
	win      *mygo.Window
	services ui.Services
}

func newApp() *app {
	a := &app{
		folder: documentFolder(),
		opened: make(chan openedFile, 4),
		preset: int(mdeditor.Notion),
		docs: [2]*mdeditor.Document{
			mdeditor.NewDocument(`# Formatting scratchpad

Select some text and use the toolbar to try **bold**, *italic*, <u>underline</u>, ~~strikethrough~~, or <mark>highlight</mark>. Try the link, superscript, and subscript controls on this paragraph.

Select this paragraph to try left, center, right, and justified alignment. Make an edit, then use Undo and Redo to compare the result.`),
			mdeditor.NewDocument(strings.ReplaceAll(`# Markdown editor playground

Edit this notebook as you go. Hover over the ticks on the right to open the outline, then click a heading to jump to it. The bright tick follows your position as you scroll.

## Formatting

Select this line to open the floating toolbar. It contains **bold**, *italic*, ***bold italic***, <u>underline</u>, ~~strikethrough~~, <BT>inline code<BT>, <mark>highlight</mark>, and <mark style="background-color:#4b836b">custom highlight</mark>.

Use superscript in E = mc<sup>2</sup> and subscript in H<sub>2</sub>O. Try a [link with a label](https://example.com/) or an autolink such as <https://example.com/>. Select the link and open the Link control to edit or remove it.

Copy a formatted selection and paste it elsewhere in the document to see which marks it keeps. A footnote mark leads to its note.[^sample]

[^sample]: This note is editable text.

This sentence ends with a hard line break.<br>
This sentence starts on the next line.

<p style="text-align:center">A centered paragraph</p>

<p style="text-align:right">A right-aligned paragraph</p>

<p style="text-align:justify">This paragraph is long enough to wrap. Resize the window to see how justification distributes the space between words on wrapped lines while the last line stays left-aligned.</p>

### Editing blocks

Type <BT>/<BT> on a blank line to search for a block type. Use the **+** beside a block to pick a type and insert it below. Open the grip menu to change a block’s type or color, duplicate it, copy it, reset its formatting, or delete it. The floating toolbar also has text and highlight color palettes for selections.

Drag this paragraph below the next one.

This paragraph is the drop target.

Switch to **Simple** to try the full formatting toolbar, including paragraph alignment and justification. Use Undo to reverse an edit.

---

## Lists and tasks

- Type <BT>-<BT> followed by a space at the start of a blank line to make a bullet.
  - A nested bullet
  - Another nested bullet
- A second bullet item

1. Gather the notes.
2. Review the draft.
   1. Check the table.
   2. Check the code sample.
3. Share the finished draft.

- [x] Open the notebook
- [ ] Toggle this task
  - [ ] Try Tab and Shift-Tab to change a task’s nesting
- [ ] Reorder a block and undo the move

## Quotes and callouts

> A quote can span more than one paragraph.
>
> > A nested quote adds another level.

> [!NOTE]
> A note can hold **formatted text** and more than one paragraph.
>
> This is the second paragraph of the note.

> [!TIP]
> Open the outline to jump back to an earlier section.

> [!IMPORTANT]
> Select the text inside a block to format it without moving the block.

> [!WARNING]
> Try Delete on a duplicate so you can compare it with the original.

> [!CAUTION]
> Use Undo after experimenting with a destructive edit.

## Tables

Click or Tab into the third column and edit a cell. The grid icon beside the active row opens **Table actions**. Add or delete rows and columns, or delete the entire table. Try Ctrl+Z to undo the change.

| Experiment | Status | Estimate |
| :--------- | :----: | -------: |
| Edit the third column | Ready | 5 min |
| Insert a row | In progress | 10 min |
| Use a line break | First line<br>Second line | 2 min |

Choose **Table** from the **+** menu or type <BT>/table<BT> on an empty line. Set the row and column counts in the dialog, then choose **Insert table**.

## Math

Inline math such as $E = mc^2$ sits within a line. Type a formula between dollar signs, or <BT>$$<BT> and Enter for one on its own lines, and click it to edit its TeX.

$$
\int_0^\infty e^{-x^2}\,dx = \frac{\sqrt{\pi}}{2}
$$

$$
A = \begin{pmatrix} a & b \\ c & d \end{pmatrix}, \quad \sum_{i=1}^{n} i = \frac{n(n+1)}{2}
$$

## Diagrams

A Mermaid block stays the text it is.

<BT><BT><BT>mermaid
flowchart LR
    subgraph Basics [Phase 0]
        A0["Data structures"] --> A1["Recursion"]
    end
<BT><BT><BT>

## Code blocks

Click inside a code block to reveal its language menu. Change the language to compare highlighting while keeping the source. To start a new block, type a fence such as <BT><BT> <BT><BT><BT>jsx <BT><BT> and press Enter.

### JSX

<BT><BT><BT>jsx
export function Status({ ready }) {
  return <strong className="status">{ready ? "Ready" : "Pending"}</strong>;
}
<BT><BT><BT>

### TSX

<BT><BT><BT>tsx
type StatusProps = { ready: boolean };

export function Status({ ready }: StatusProps) {
  return <strong>{ready ? "Ready" : "Pending"}</strong>;
}
<BT><BT><BT>

### Go

<BT><BT><BT>go
package main

import "fmt"

func main() {
    fmt.Println("Hello from the Markdown editor")
}
<BT><BT><BT>

#### Plain text

<BT><BT><BT>
A fenced block with no language.
<BT><BT><BT>

## Images

Click the image to reveal the inspector. Drag either resize handle, or use the inspector to change its alignment or delete it. Replace this preview with a local image to try **Original size**.

![Markdown editor preview](editor-preview.png)

---

## HTML blocks

Markdown can carry HTML. This README header centers its paragraphs with <BT>align<BT>, links badges and text, and picks an image inside a <BT>picture<BT>. The demo draws a placeholder for every image it has no file for.

<p align="center">
  <img src="docs/icon.png" width="96" alt="lazygitGo icon">
</p>

<h1 align="center">lazygitGo</h1>

<p align="center">
  <strong>A native desktop Git client with Lazygit's engine, a visual history, and a built-in code editor.</strong>
</p>

<p align="center">
  <a href="https://github.com/FleetingEcho/lazygitGo/releases"><img alt="Release" src="https://img.shields.io/github/v/release/FleetingEcho/lazygitGo?display_name=tag&color=2f81f7"></a>
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-3fb950"></a>
  <img alt="Platforms" src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-8957e5">
  <img alt="Go" src="https://img.shields.io/badge/built%20with-Go-00add8">
</p>

<p align="center">
  <a href="https://github.com/FleetingEcho/lazygitGo/releases"><b>Download</b></a> ·
  <a href="#install">Install</a> ·
  <a href="#what-you-can-do">Features</a> ·
  <a href="#keyboard-first">Shortcuts</a> ·
  <a href="docs/guide.md">Guide</a> ·
  <a href="README-CN.md">简体中文</a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/graph.png">
    <source media="(prefers-color-scheme: light)" srcset="docs/screenshots/graph.png">
    <img src="docs/screenshots/graph.png" alt="lazygitGo Graph: contributors, commit activity, languages, branch health, code changes and the working tree">
  </picture>
</p>

---

## Outline depth

The outline rail lists every heading level, down to the sixth. A table of contents block, <BT>[TOC]<BT> alone on a line, lists them in the text too:

[TOC]

### Third level

#### Fourth level

##### Fifth level

###### One last heading

Scroll back up and watch the outline follow.`, "<BT>", "`")),
		},
	}
	a.images = newImageStore()
	withDemoImage(a.docs[mdeditor.Notion], a.images)
	a.splitWidth = 440
	for i, doc := range a.docs {
		binding, err := mdeditor.NewBinding(doc)
		if err != nil {
			panic(fmt.Errorf("markdown-editor: bind documents: %w", err))
		}
		a.bindings[i] = binding
		doc.SetSelection(0, 0)
	}
	return a
}

// withDemoImage initializes the sample's local image placeholder so the
// inspector can be tried offline.
func withDemoImage(doc *mdeditor.Document, images *imageStore) {
	paintDemoImages(doc, images)
	doc.SetText(doc.Rich().Text())
}

// restoreDemoImage restores view-only paint callbacks after raw imports. It
// never uses SetText, so rich boundaries, selection and undo are not reset.
func restoreDemoImage(doc *mdeditor.Document, images *imageStore) {
	if doc == nil {
		return
	}
	anchor, caret := doc.Selection()
	paintDemoImages(doc, images)
	// Setting even the same selection reveals the visual caret. Preserve
	// the viewport established by the source binding when no repair moved it.
	if afterAnchor, afterCaret := doc.Selection(); afterAnchor != anchor || afterCaret != caret {
		doc.SetSelection(anchor, caret)
	}
}

func cMuted() ui.Color { return ui.RGBA(255, 255, 255, 0.75) }

func (a *app) view(c *ui.Context) {
	a.services, a.locale = c.Services(), c.Locale()
	a.takeOpened()
	a.loadSettings()
	a.images.pump(c.Services(), a.docs[:])
	window := ui.Column(c).Fill()
	// A Markdown file dropped beside the editor opens too.
	a.dropMarkdown(window.DroppedFiles())
	window.Children(func() {
		ui.Row(c).Gap(10).Padding(8, 14).AlignItems(ui.Center).Children(func() {
			ui.Segmented(c, &a.preset, "Simple", "Notion").Label("Editor preset")
			about := "one rich-text engine · two presets"
			if file := a.files[a.preset]; file != "" {
				about = file
			}
			ui.Text(c, about).SingleLine().MinWidth(0).TextColor(c.Theme().TextMuted).FontSize(12)
			ui.Toggle(c, &a.split, "Side by side")
		})
		doc := a.docs[a.preset]
		if a.split {
			a.splitView(c, doc)
			return
		}
		view := a.visualEditor(c, doc, false)
		if view.Changed() {
			// Apps should persist doc.Rich().Text() as JSON here. Markdown is
			// import/export; JSON keeps alignment and paragraph identity.
			_ = doc.Markdown()
		}
	})
}

// folderOf is a document's folder, its project: where the file it was opened
// from is, and the app's for the samples.
func (a *app) folderOf(preset int) string {
	if file := a.files[preset]; file != "" {
		return filepath.Dir(file)
	}
	return a.folder
}

// loadSettings gives the documents the settings their projects keep.
func (a *app) loadSettings() {
	for i, doc := range a.docs {
		folder := a.folderOf(i)
		if a.settingsOf[i] == folder {
			continue
		}
		a.settingsOf[i] = folder
		settings, ok, err := loadImageSettings(folder)
		if err != nil {
			log.Printf("Project settings: %v", err)
		}
		if ok {
			doc.SetImageSettings(settings)
		}
	}
}

// keepImageSettings saves what the user changed as the project's, which all of
// its documents then have.
func (a *app) keepImageSettings(settings mdeditor.ImageSettings) {
	project := a.folderOf(a.preset)
	for i, doc := range a.docs {
		if a.folderOf(i) == project {
			doc.SetImageSettings(settings)
		}
	}
	if err := saveImageSettings(project, settings); err != nil {
		log.Printf("Project settings: %v", err)
	}
}

// visualEditor builds the visual pane. Beside the source it is a read-only
// preview: while both are open only the source is edited, which keeps the two
// from fighting over states Markdown cannot spell (empty list items, empty
// paragraphs with alignment). Close the source to edit visually.
func (a *app) visualEditor(c *ui.Context, doc *mdeditor.Document, preview bool) mdeditor.View {
	files, openLocal := a.fileOptions()
	options := mdeditor.Options{FileStore: files, OpenLocalLink: openLocal, Preset: mdeditor.Preset(a.preset), ReadOnly: preview, SourceMode: true, StatusBar: true, Messages: editorMessages(c.Locale()),
		ImagePicker: a.pickImage, ImageStore: storeImages(a.folderOf(a.preset)), ImageBase: a.folderOf(a.preset), OpenMarkdown: a.openMarkdownOption(), DownloadMarkdown: a.downloadMarkdown, DownloadImage: a.downloadImage, OnImageSettings: a.keepImageSettings, OnError: func(err error) { log.Print(err) }}
	// A document opened from a file starts an editor of its own.
	return mdeditor.Editor(c.Key(doc), doc, options)
}

func (a *app) splitView(c *ui.Context, doc *mdeditor.Document) {
	binding := a.bindings[a.preset]
	var raw mdeditor.RawView
	var visual mdeditor.View
	ui.Split(c, &a.splitWidth, func() {
		ui.Column(c).Fill().Padding(16, 12).Gap(8).Background(c.Theme().Background).Children(func() {
			ui.Text(c, "Markdown source").TextColor(c.Theme().Text).FontSize(12)
			ui.Text(c, "Edit the source; the preview on the right is read-only").TextColor(c.Theme().TextMuted).FontSize(11)
			raw = binding.RawEditor(c, editorMessages(c.Locale()))
			raw.FillWidth().Grow(1).MinHeight(0).FontSize(13)
		})
	}, func() {
		visual = a.visualEditor(c, doc, true)
	}).SplitReset(440).FillWidth().Grow(1).MinHeight(0)
	changes, err := binding.Synchronize(raw, visual)
	if err != nil {
		log.Printf("Markdown source sync: %v", err)
	}
	if changes.RichChanged || changes.Reset {
		restoreDemoImage(doc, a.images)
	}
	if visual.Changed() {
		// JSON keeps alignment, attachment runtime state and paragraph identity.
		_ = doc.Markdown()
	}
}

func (a *app) pickImage(ctx context.Context) (mdeditor.Image, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent: a.win, Title: "Choose an image",
		Filters: []mygo.FileFilter{{Name: "Images", MIMETypes: []string{"image/*"}}},
	})
	if err != nil || len(paths) == 0 {
		return mdeditor.Image{}, err
	}
	select {
	case <-ctx.Done():
		return mdeditor.Image{}, ctx.Err()
	default:
	}
	info, err := os.Stat(paths[0])
	if err != nil {
		return mdeditor.Image{}, err
	}
	if info.Size() > 20<<20 {
		return mdeditor.Image{}, fmt.Errorf("image is larger than 20 MB")
	}
	data, err := os.ReadFile(paths[0])
	if err != nil {
		return mdeditor.Image{}, err
	}
	bitmap, err := ui.DecodeBitmap(data)
	if err != nil {
		return mdeditor.Image{}, err
	}
	w, h := ui.ImageSize(bitmap)
	if w > 640 {
		h, w = h*640/w, 640
	}
	return mdeditor.Image{Name: filepath.Base(paths[0]), URL: paths[0], Source: bitmap, Width: w, Height: h}, nil
}

func main() {
	a := newApp()
	a.images.fetch = fetchImage
	a.confirm = a.askToReplace
	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title: "Markdown Editor", Width: 1000, Height: 720,
			MinWidth: 640, MinHeight: 460,
			Content: ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

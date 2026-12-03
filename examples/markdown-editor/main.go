// Markdown-editor demonstrates ui/mdeditor's Simple, Notion and Agent
// presets over one pure-Go richtext engine.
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
	"github.com/egoist/mygo/ui/richtext"
)

type app struct {
	preset     int
	dark       bool
	split      bool
	splitWidth float32
	docs       [3]*mdeditor.Document
	bindings   [3]*mdeditor.Binding
	agent      demoAgent
	win        *mygo.Window
}

func newApp() *app {
	a := &app{
		dark:   true,
		preset: int(mdeditor.Notion),
		docs: [3]*mdeditor.Document{
			mdeditor.NewDocument(`# Formatting scratchpad

Select some text and use the toolbar to try **bold**, *italic*, <u>underline</u>, ~~strikethrough~~, or <mark>highlight</mark>. Try the link, superscript, and subscript controls on this paragraph.

Select this paragraph to try left, center, right, and justified alignment. Make an edit, then use Undo and Redo to compare the result.`),
			mdeditor.NewDocument(strings.ReplaceAll(`# Markdown editor playground

Edit this notebook as you go. Hover over the ticks on the right to open the outline, then click a heading to jump to it. The bright tick follows your position as you scroll.

## Formatting

Select this line to open the floating toolbar. It contains **bold**, *italic*, ***bold italic***, <u>underline</u>, ~~strikethrough~~, <BT>inline code</BT>, <mark>highlight</mark>, and <mark style="background-color:#4b836b">custom highlight</mark>.

Use superscript in E = mc<sup>2</sup> and subscript in H<sub>2</sub>O. Try a [link with a label](https://example.com/) or an autolink such as <https://example.com/>. Select the link and open the Link control to edit or remove it.

Copy a formatted selection and paste it elsewhere in the document to see which marks it keeps. Imported footnotes appear as bracketed notes.[^sample]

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

Switch to **Simple** to try the full formatting toolbar, including paragraph alignment and justification. Use the theme button to compare light and dark, and Undo to reverse an edit.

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

## Agent review

Switch to **Agent** and select a paragraph. Ask the demo agent to revise it, then compare the original with the proposed text. Try accepting, rejecting, navigating between changes, or stopping a request. The Agent toolbar also has zoom controls.

### Try a small revision

The draft has teh typo. Ask the demo agent to fix it.

#### Review the result

Accept a suggestion and use Undo to restore the original.

##### Compare appearances

Use the theme control to switch between light and dark.

###### One last heading

Scroll back up and watch the outline follow.`, "<BT>", "`")),
			mdeditor.NewDocument(`# Agent review

Select the practice paragraph to scope a request to it. Leave the selection empty to let the demo agent consider the whole document.

## Practice paragraph

The draft has teh typo. Ask the demo agent to fix it.

## Review suggestions

Press Enter in the prompt to send, or Shift-Enter to add a line. Compare the proposed change with the original, then accept it, reject it, or use Stop while the request is running. Try Undo after accepting a proposal.

The demo backend runs locally. Use the zoom controls in the toolbar to change the page scale.`),
		},
	}
	withDemoImage(a.docs[mdeditor.Notion])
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
func withDemoImage(doc *mdeditor.Document) {
	paintDemoImages(doc)
	doc.SetText(doc.Rich().Text())
}

// restoreDemoImage restores view-only paint callbacks after raw imports. It
// never uses SetText, so rich boundaries, selection and undo are not reset.
func restoreDemoImage(doc *mdeditor.Document) {
	if doc == nil {
		return
	}
	anchor, caret := doc.Selection()
	paintDemoImages(doc)
	// Setting even the same selection reveals the visual caret. Preserve
	// the viewport established by the source binding when no repair moved it.
	if afterAnchor, afterCaret := doc.Selection(); afterAnchor != anchor || afterCaret != caret {
		doc.SetSelection(anchor, caret)
	}
}

func paintDemoImages(doc *mdeditor.Document) {
	if doc == nil {
		return
	}
	rich := doc.Rich()
	rich.Edit(func(e *richtext.Edit) {
		for i, run := range e.Text().Runs(0, e.Text().Len()) {
			at := run.Attributes.Attachment
			if at == nil || at.URL != "editor-preview.png" || at.Draw != nil {
				continue
			}
			cloned := *at
			cloned.Width, cloned.Height = 560, 320
			cloned.Draw = func(p *ui.Painter, r ui.Rect) {
				p.Clip(r, 8, func() {
					p.Fill(r, ui.Hex("#172235"), 8)
					p.Fill(ui.Rect{X: r.X + r.W/2, Y: r.Y, W: r.W / 2, H: r.H}, ui.Hex("#176479").Alpha(0.55), 8)
					title := ui.ShapeText("Markdown\nEditor Preview", ui.Font{Size: r.H * 0.15, Weight: 700, LineHeight: 1.1}, r.W-48)
					_, th := title.Size()
					p.TextLayout(title, r.X+24, r.Y+r.H*0.28-th/4, ui.RGB(255, 255, 255))
					subtitle := ui.ShapeText("Resize or align this image", ui.Font{Size: r.H * 0.07, Weight: 700}, r.W-48)
					p.TextLayout(subtitle, r.X+24, r.Y+r.H*0.70, ui.RGB(255, 255, 255))
					if r.H > 120 {
						note := ui.ShapeText("Choose Replace to use your own image", ui.Font{Size: r.H * 0.05}, r.W-48)
						p.TextLayout(note, r.X+24, r.Y+r.H*0.85, cMuted())
					}
				})
			}
			attrs := run.Attributes
			attrs.Attachment = &cloned
			e.ReplaceString(i, i+1, string(richtext.ObjectReplacement), attrs)
		}
	})
}

func cMuted() ui.Color { return ui.RGBA(255, 255, 255, 0.75) }

func (a *app) view(c *ui.Context) {
	ui.Column(c).Fill().Children(func() {
		ui.Row(c).Gap(10).Padding(8, 14).AlignItems(ui.Center).Children(func() {
			ui.Segmented(c, &a.preset, "Simple", "Notion", "Agent").Label("Editor preset")
			ui.Text(c, "one rich-text engine · three presets").TextColor(c.Theme().TextMuted).FontSize(12)
			ui.Toggle(c, &a.split, "Source")
		})
		doc := a.docs[a.preset]
		if a.split {
			a.splitView(c, doc)
			return
		}
		view := a.visualEditor(c, doc)
		if view.Changed() {
			// Apps should persist doc.Rich().Text() as JSON here. Markdown is
			// import/export; JSON keeps alignment and paragraph identity.
			_ = doc.Markdown()
		}
	})
}

func (a *app) visualEditor(c *ui.Context, doc *mdeditor.Document) mdeditor.View {
	options := mdeditor.Options{Preset: mdeditor.Preset(a.preset), Dark: &a.dark,
		ImagePicker: a.pickImage, DownloadMarkdown: a.downloadMarkdown, OnError: func(err error) { log.Print(err) }}
	if a.preset == int(mdeditor.AgentPreset) {
		options.Agent = a.agent
	}
	return mdeditor.Editor(c.Key(a.preset), doc, options)
}

func (a *app) splitView(c *ui.Context, doc *mdeditor.Document) {
	binding := a.bindings[a.preset]
	var raw mdeditor.RawView
	var visual mdeditor.View
	ui.Split(c, &a.splitWidth, func() {
		ui.Column(c).Fill().Padding(16, 12).Gap(8).Background(c.Theme().Background).Children(func() {
			ui.Text(c, "Markdown source").TextColor(c.Theme().Text).FontSize(12)
			ui.Text(c, "Edit either pane; they update together").TextColor(c.Theme().TextMuted).FontSize(11)
			raw = binding.RawEditor(c)
			raw.FillWidth().Grow(1).MinHeight(0).FontSize(13)
		})
	}, func() {
		visual = a.visualEditor(c, doc)
	}).SplitReset(440).FillWidth().Grow(1).MinHeight(0)
	changes, err := binding.Synchronize(raw, visual)
	if err != nil {
		log.Printf("Markdown source sync: %v", err)
	}
	if changes.RichChanged || changes.Reset {
		restoreDemoImage(doc)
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

// demoAgent is a deterministic local backend, not a network service. It uses
// the request's structured paragraph mapping and respects cancellation.
type demoAgent struct{}

func (demoAgent) Edit(ctx context.Context, request mdeditor.Request, out chan<- mdeditor.Proposal) error {
	paragraphs := make(map[string]string, len(request.Paragraphs))
	for _, paragraph := range request.Paragraphs {
		paragraphs[paragraph.ID] = paragraph.Markdown
	}
	for i, id := range request.Scope {
		markdown := paragraphs[id]
		if markdown == "" {
			continue
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		replacement := strings.ReplaceAll(markdown, " teh ", " the ")
		if replacement == markdown {
			replacement = strings.TrimRight(markdown, " \n") + " ✨"
		}
		out <- mdeditor.Proposal{ChangeID: fmt.Sprintf("demo-%d", i+1), ParagraphID: id, NewMarkdown: replacement}
	}
	out <- mdeditor.Proposal{Done: true}
	return nil
}

func main() {
	a := newApp()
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

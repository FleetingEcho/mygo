package mdeditor

import (
	"context"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"
)

// Preset selects an option bundle, not a different document engine.
type Preset uint8

const (
	// Simple is a toolbar above a centered reading column (the zero preset).
	Simple Preset = iota
	// Notion adds block handles, a slash menu and an outline rail.
	Notion
	// AgentPreset adds an agent prompt bar and change review. It is named
	// AgentPreset because Agent is the backend interface's name.
	AgentPreset
)

// Theme wraps the native controls' theme and richtext's theme. Nil fields
// follow the window (and Options.Dark when set).
type Theme struct {
	Chrome   *ui.Theme
	RichText *richtext.Theme
}

// ToolbarOptions configures the shared toolbar. In Options, nil selects the
// preset's toolbar and a non-nil zero value selects no toolbar. Zoom adds the
// agent preset's zoom-out, zoom-level and zoom-in controls.
type ToolbarOptions struct {
	Zoom bool
	// Minimal selects only undo/redo and an optional theme toggle, the
	// Notion preset's top bar.
	Minimal bool
}

// SlashKind identifies a slash-menu block command.
type SlashKind uint8

const (
	SlashText SlashKind = iota
	SlashHeading
	SlashBullet
	SlashNumbered
	SlashTask
	SlashQuote
	SlashCode
	SlashTable
	SlashRule
	SlashImage
	SlashCallout
)

// SlashItem is one block offered by the slash menu. Keywords is an optional
// space-separated list of additional fuzzy-search terms.
type SlashItem struct {
	Title, Description, Keywords string
	Kind                         SlashKind
	Level                        int
	Language, Callout            string
}

// Image is an image chosen and decoded by the application.
type Image struct {
	Name, URL     string
	Source        ui.ImageSource
	Width, Height float32
	// Draw optionally paints instead of Source, for app-generated previews.
	Draw func(*ui.Painter, ui.Rect)
}

// ImagePicker chooses and decodes an image off the main thread. The editor
// inserts its result as one undo step on the main thread. Returning
// context.Canceled or an empty Image inserts nothing.
type ImagePicker func(ctx context.Context) (Image, error)

// Options configure Editor. Zero values choose a Simple editor with its
// standard toolbar and a 720-DIP maximum reading column.
type Options struct {
	Preset  Preset
	Toolbar *ToolbarOptions
	Bubble  bool
	// Slash uses the default block items when nil and disables the menu when
	// non-nil and empty. Notion enables it by default.
	Slash   []SlashItem
	Handles bool
	Outline bool
	Agent   Agent
	Theme   *Theme
	Width   float32
	// Dark optionally scopes the editor to light or dark and adds its theme
	// toggle. Nil follows the window theme.
	Dark               *bool
	ReadOnly           bool
	Label, Placeholder string
	ImagePicker        ImagePicker
	// DownloadMarkdown receives the whole document as Markdown on the UI
	// thread. A nil callback disables the toolbar's Download Markdown action.
	DownloadMarkdown func(markdown string)
	// OnError reports asynchronous image and agent failures. Nil ignores them;
	// synchronous command errors remain the caller's responsibility.
	OnError func(error)
}

func (o Options) width() float32 {
	if o.Width > 0 {
		return o.Width
	}
	return 720
}

func (o Options) toolbar() (*ToolbarOptions, bool) {
	if o.Toolbar != nil {
		// A non-nil zero config suppresses the toolbar; otherwise it augments
		// the preset's controls.
		return o.Toolbar, *o.Toolbar != (ToolbarOptions{})
	}
	switch o.Preset {
	case Notion:
		return &ToolbarOptions{Minimal: true}, true
	case AgentPreset:
		return &ToolbarOptions{Zoom: true}, true
	default:
		return &ToolbarOptions{}, true
	}
}

func (o Options) slash() ([]SlashItem, bool) {
	if o.Slash != nil {
		return o.Slash, len(o.Slash) > 0
	}
	if o.Preset == Notion {
		return DefaultSlashItems(), true
	}
	return nil, false
}

// DefaultSlashItems returns a fresh copy of the standard block menu.
func DefaultSlashItems() []SlashItem {
	return []SlashItem{
		{Title: "Text", Description: "Plain paragraph", Keywords: "plain body", Kind: SlashText},
		{Title: "Heading 1", Description: "Large section heading", Keywords: "h1 title", Kind: SlashHeading, Level: 1},
		{Title: "Heading 2", Description: "Medium section heading", Keywords: "h2", Kind: SlashHeading, Level: 2},
		{Title: "Heading 3", Description: "Small section heading", Keywords: "h3", Kind: SlashHeading, Level: 3},
		{Title: "Bulleted list", Description: "Unordered list item", Keywords: "unordered bullet", Kind: SlashBullet},
		{Title: "Numbered list", Description: "Ordered list item", Keywords: "ordered number", Kind: SlashNumbered},
		{Title: "Task", Description: "Checklist item", Keywords: "todo check", Kind: SlashTask},
		{Title: "Quote", Description: "Quotation block", Kind: SlashQuote},
		{Title: "Code", Description: "Fenced code block", Keywords: "pre monospace", Kind: SlashCode},
		{Title: "Table", Description: "Choose the number of rows and columns", Kind: SlashTable},
		{Title: "Divider", Description: "Horizontal rule", Keywords: "rule hr separator", Kind: SlashRule},
		{Title: "Image", Description: "Choose an image", Keywords: "picture photo upload", Kind: SlashImage},
		{Title: "Callout", Description: "Highlighted note", Keywords: "note alert info", Kind: SlashCallout, Callout: "NOTE"},
	}
}

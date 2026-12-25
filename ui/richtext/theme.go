package richtext

import (
	"math"

	"github.com/egoist/mygo/style"
)

// Theme is how the editor's text looks: its colors, the font of code, the
// styles of headings, and the room of paragraphs, lists, quotations and
// blocks of code. What it leaves zero takes the value of DefaultTheme, so
// that a theme sets only what it changes:
//
//	richtext.Editor(doc, richtext.EditorOptions{Theme: &richtext.Theme{Link: s.Hex("#7c3aed")}})
//
// Its colors may be the window theme's (style.Palette), which follow its
// appearance. Lengths in ems are times the editor's font size
// (EditorOptions.FontSize).
type Theme struct {
	// Text colors text, Muted the placeholder, the text of tasks done and
	// the boxes of those to do, and Link links.
	Text, Muted, Link style.Color
	// Caret colors the caret, and Selection is behind the text selected.
	Caret, Selection style.Color

	// CodeFont is the family of code, the system's monospaced font when
	// empty, and CodeSize its size in ems: 0.92. Code colors code, within
	// text and in blocks, the Text color by default.
	CodeFont string
	CodeSize float32
	Code     style.Color
	// InlineCode colors code within text, in place of Code. Zero is Code.
	InlineCode style.Color
	// CodePadding is the room in DIPs beside code within text, which also
	// shows apart the two places of the caret at its edges. Zero is none.
	CodePadding float32
	// CodeBackground is behind code within text, which it hugs with
	// rounded corners.
	CodeBackground style.Color
	// CodeBlockBackground fills blocks of code, with corners of
	// CodeBlockRadius ems (0.3) and CodeBlockPadding ems of room inside:
	// 0.7 across, and 0.5 at their top and bottom.
	CodeBlockBackground style.Color
	CodeBlockRadius     float32
	CodeBlockPadding    [2]float32
	// CalloutBackground fills alert quotations, with corners of
	// CalloutRadius ems (0.35) and CalloutPadding ems inside (0.7 across,
	// 0.5 down). CalloutText colors their text, Text by default.
	CalloutBackground, CalloutText style.Color
	CalloutRadius                  float32
	CalloutPadding                 [2]float32

	// TableHeaderWeight is the weight of a table's header: 700.
	TableHeaderWeight int
	// TableBorder draws a table's grid, the window theme's Border by
	// default, and TableHeaderBackground fills its header, the
	// CodeBlockBackground by default. TableCellPadding is the room around
	// a cell's text, in ems: 0.6 across and 0.4 down. TableSpacing is the
	// room above and below a table, in ems: 0.6; its rows touch.
	TableBorder, TableHeaderBackground style.Color
	TableCellPadding                   [2]float32
	TableSpacing                       float32
	// TableFill has a table span the editor's width, as a web page's
	// table 100% wide: the room its columns leave is shared among them in
	// proportion to their widths. Without it a table is as wide as its
	// cells.
	TableFill bool

	// Headings are the styles of headings of levels 1 to 6.
	Headings [6]HeadingStyle

	// FirstLineIndent indents the first line of a body paragraph by that
	// many ems, as printed prose sets paragraphs apart, but for the first
	// after a heading, a list, a block of code, a paragraph aligned
	// otherwise or an empty one: 0, none.
	FirstLineIndent float32
	// ParagraphSpacing separates consecutive body paragraphs, in ems.
	// It also separates code blocks and callouts from body text, lists
	// and one another. Zero leaves no gap.
	ParagraphSpacing float32

	// Indent is how far a level of a list or of indentation goes, in ems,
	// a list's markers in that room: 1.7.
	Indent float32
	// TaskInset moves task text this many ems past the list indent.
	// The check box takes the first em, so positive values below one
	// count as one. Zero keeps the check box in the list indent.
	TaskInset float32
	// PlainTasksDone leaves the text of tasks done as it is, their box
	// alone telling, rather than muted and struck through.
	PlainTasksDone bool
	// Marker colors the bullets and numbers of lists, the Text color by
	// default. Checkbox fills the boxes of tasks done, and Checkmark draws
	// their checks: white.
	Marker, Checkbox, Checkmark style.Color
	// QuoteBar colors the bar along quotations, QuoteBarWidth DIPs wide
	// (3), and QuoteText their text, the Muted color by default.
	QuoteBar, QuoteText style.Color
	QuoteBarWidth       float32
	// QuoteIndent is how far a level of quotation goes, in ems, its bar
	// at its start: three quarters of Indent when zero.
	QuoteIndent float32
	// RuleColor draws horizontal rules, RuleWidth DIPs thick (1).
	RuleColor style.Color
	RuleWidth float32

	// Padding is the room around the text of an Editor, in DIPs across
	// and down: 12 and 10. An EditorBase has none, its room the app's.
	Padding [2]float32
}

// HeadingStyle is how headings of one level look.
type HeadingStyle struct {
	// Size is their size in ems, and Weight their weight: 700.
	Size   float32
	Weight int
	// Color colors them, the Text color by default.
	Color style.Color
	// Top is the room above them in ems of their size, unless they start
	// the text: 0.6. Bottom is that below them in ems of the text: 0.25.
	Top, Bottom float32
	// LineHeight is the height of their lines in ems of their size; zero
	// takes the text's.
	LineHeight float32
}

// headingSizes are the default sizes of headings, in ems.
var headingSizes = [6]float32{1.8, 1.45, 1.2, 1.1, 1, 0.9}

// DefaultTheme returns the editor's theme: the window theme's text,
// muted, accent, selection and border colors, code tinted with its text
// color, and headings from 1.8 times the text down to 0.9.
func DefaultTheme() *Theme {
	th := defaultTheme()
	return &th
}

func defaultTheme() Theme {
	p := style.Palette
	th := Theme{
		Text:                p.Text,
		Muted:               p.TextMuted,
		Link:                p.Accent,
		Caret:               p.Text,
		Selection:           p.Selection,
		CodeFont:            "monospace",
		CodeSize:            0.92,
		Code:                p.Text,
		CodeBackground:      p.Text.Alpha(0.07),
		CodeBlockBackground: p.Text.Alpha(0.07),
		CodeBlockRadius:     0.3,
		CodeBlockPadding:    [2]float32{0.7, 0.5},
		CalloutBackground:   p.Accent.Alpha(0.09),
		CalloutText:         p.Text,
		CalloutRadius:       0.35,
		CalloutPadding:      [2]float32{0.7, 0.5},
		TableHeaderWeight:   700,
		TableBorder:         p.Border,
		TableCellPadding:    [2]float32{0.6, 0.4},
		TableSpacing:        0.6,
		Indent:              1.7,
		Marker:              p.Text,
		Checkbox:            p.Accent,
		Checkmark:           style.RGB(255, 255, 255),
		QuoteBar:            p.Border,
		QuoteText:           p.TextMuted,
		QuoteBarWidth:       3,
		RuleColor:           p.Border,
		RuleWidth:           1,
		Padding:             [2]float32{12, 10},
	}
	th.TableHeaderBackground = th.CodeBlockBackground
	for i, size := range headingSizes {
		th.Headings[i] = HeadingStyle{Size: size, Weight: 700, Color: p.Text, Top: 0.6, Bottom: 0.25}
	}
	return th
}

// resolve returns th with what it leaves zero taken from def; the colors
// that default to others of th take those. FirstLineIndent and
// ParagraphSpacing are none by default, as zero.
func resolve(th *Theme, def *Theme) Theme {
	if th == nil {
		return *def
	}
	out := *th
	f := func(v *float32, d float32) {
		if *v == 0 {
			*v = d
		}
	}
	c := func(v *style.Color, d style.Color) {
		if !v.IsSet() {
			*v = d
		}
	}
	c(&out.Text, def.Text)
	c(&out.Muted, def.Muted)
	c(&out.Link, def.Link)
	c(&out.Caret, out.Text)
	c(&out.Selection, def.Selection)
	if out.CodeFont == "" {
		out.CodeFont = def.CodeFont
	}
	f(&out.CodeSize, def.CodeSize)
	c(&out.Code, out.Text)
	c(&out.CodeBackground, def.CodeBackground)
	c(&out.CodeBlockBackground, def.CodeBlockBackground)
	f(&out.CodeBlockRadius, def.CodeBlockRadius)
	f(&out.CodeBlockPadding[0], def.CodeBlockPadding[0])
	f(&out.CodeBlockPadding[1], def.CodeBlockPadding[1])
	c(&out.CalloutBackground, def.CalloutBackground)
	c(&out.CalloutText, out.Text)
	f(&out.CalloutRadius, def.CalloutRadius)
	f(&out.CalloutPadding[0], def.CalloutPadding[0])
	f(&out.CalloutPadding[1], def.CalloutPadding[1])
	if out.TableHeaderWeight == 0 {
		out.TableHeaderWeight = def.TableHeaderWeight
	}
	c(&out.TableBorder, def.TableBorder)
	c(&out.TableHeaderBackground, out.CodeBlockBackground)
	f(&out.TableCellPadding[0], def.TableCellPadding[0])
	f(&out.TableCellPadding[1], def.TableCellPadding[1])
	f(&out.TableSpacing, def.TableSpacing)
	for i := range out.Headings {
		h, d := &out.Headings[i], def.Headings[i]
		f(&h.Size, d.Size)
		if h.Weight == 0 {
			h.Weight = d.Weight
		}
		c(&h.Color, out.Text)
		f(&h.Top, d.Top)
		f(&h.Bottom, d.Bottom)
	}
	f(&out.Indent, def.Indent)
	c(&out.Marker, out.Text)
	c(&out.Checkbox, def.Checkbox)
	c(&out.Checkmark, def.Checkmark)
	c(&out.QuoteBar, def.QuoteBar)
	c(&out.QuoteText, out.Muted)
	f(&out.QuoteBarWidth, def.QuoteBarWidth)
	c(&out.RuleColor, def.RuleColor)
	f(&out.RuleWidth, def.RuleWidth)
	f(&out.Padding[0], def.Padding[0])
	f(&out.Padding[1], def.Padding[1])
	return out
}

// legible returns the color text of color fg takes on the opaque background
// back: the default color black or white where it is not legible on it, as
// text on a highlight. A color the document or a span hook gives (chosen) is
// the user's choice, as red text on a green highlight: it is kept unless it
// is all but invisible there (visibleContrast).
func legible(fg, back style.Color, chosen bool) style.Color {
	shown := contrast(fg.Over(back), back)
	if chosen && shown >= visibleContrast || shown >= 4.5 {
		return fg
	}
	if black := style.RGB(0, 0, 0); contrast(black, back) >= 4.5 {
		return black
	}
	return style.RGB(255, 255, 255)
}

// visibleContrast is the contrast below which a chosen color of text is
// changed for one legible on its background: its letters could not be told
// from it.
const visibleContrast = 1.5

// contrast is WCAG's contrast ratio of two opaque colors.
func contrast(a, b style.Color) float64 {
	l1, l2 := luminance(a), luminance(b)
	return (max(l1, l2) + 0.05) / (min(l1, l2) + 0.05)
}

func luminance(c style.Color) float64 {
	ch := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(c.R) + 0.7152*ch(c.G) + 0.0722*ch(c.B)
}

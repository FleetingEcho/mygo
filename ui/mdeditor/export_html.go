package mdeditor

import (
	"html"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui/richtext"
	xhtml "golang.org/x/net/html"
)

// The elements of the document's own HTML that an exported page keeps: those
// that hold text, and those within a line of it.
var (
	inlineTags = tagSet("a abbr audio b bdi bdo big br cite code del dfn em font i img ins kbd mark picture q rp rt ruby s samp small source span strike strong sub sup time track tt u var video wbr")
	blockTags  = tagSet("address article aside blockquote caption center col colgroup dd details div dl dt figcaption figure footer h1 h2 h3 h4 h5 h6 header hr li main nav ol p pre section summary table tbody td tfoot th thead tr ul")
	voidTags   = tagSet("br col hr img source track wbr")
	// skippedTags go with what is in them. Of others not kept, the text stays.
	skippedTags = tagSet("applet canvas frameset iframe math noembed noframes noscript object plaintext script select style svg template textarea title xmp")
)

func tagSet(names string) map[string]bool {
	set := map[string]bool{}
	for name := range strings.FieldsSeq(names) {
		set[name] = true
	}
	return set
}

// html writes a piece of the document's own HTML, which may leave tags open
// for what comes after it, keeping only what is on the lists.
func (x *exporter) html(source string, inline bool) {
	z := xhtml.NewTokenizer(strings.NewReader(source))
	for {
		kind := z.Next()
		if kind == xhtml.ErrorToken {
			return
		}
		token := z.Token()
		name := token.Data
		if x.skip != "" {
			if name == x.skip {
				switch kind {
				case xhtml.StartTagToken:
					x.depth++
				case xhtml.EndTagToken:
					if x.depth--; x.depth == 0 {
						x.skip = ""
					}
				}
			}
			continue
		}
		switch kind {
		case xhtml.TextToken:
			x.text(richtext.ExpandEmoji(token.Data, emojiNamed))
		case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
			switch {
			case skippedTags[name] || x.o.Print && (name == "video" || name == "audio"):
				if x.o.Print && !skippedTags[name] {
					if src, _, ok := mediaTag(source); ok {
						x.placeholder("", src)
					}
				}
				// HTML has no element closed by its own slash.
				if kind == xhtml.StartTagToken {
					x.skip, x.depth = name, 1
				}
			case !inlineTags[name] && (inline || !blockTags[name]):
			case name == "img":
				x.rawImage(token)
			case name == "source" && slices.Contains(x.raw, "picture") && (x.o.Print || x.o.Image != nil):
				// The <img> is the picture that was read.
			default:
				x.b.WriteString("<" + name + x.attributes(token) + ">")
				if !voidTags[name] {
					x.raw = append(x.raw, name)
				}
			}
		case xhtml.EndTagToken:
			for i := len(x.raw) - 1; i >= x.floor; i-- {
				if x.raw[i] == name {
					x.closeRaw(i)
					break
				}
			}
		}
	}
}

// rawImage writes an <img> as the pictures of Markdown are.
func (x *exporter) rawImage(token xhtml.Token) {
	at := &richtext.Attachment{Sized: true}
	for _, a := range token.Attr {
		switch a.Key {
		case "src":
			at.URL = a.Val
		case "alt":
			at.Name = a.Val
		case "title":
			at.Title = a.Val
		case "width":
			at.Width = imageLength(a.Val)
			if n, ok := strings.CutSuffix(strings.TrimSpace(a.Val), "%"); ok {
				at.Percent = min(imageLength(n), 100)
			}
		case "height":
			at.Height = imageLength(a.Val)
		}
	}
	x.picture(at)
}

func imageLength(s string) float32 {
	n := 0
	for _, r := range strings.TrimSuffix(strings.TrimSpace(s), "px") {
		if r < '0' || r > '9' || n > 10000 {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return float32(n)
}

// attributes returns the attributes of a tag that are kept, escaped.
func (x *exporter) attributes(token xhtml.Token) string {
	var b strings.Builder
	seen := map[string]bool{}
	add := func(key, value string) {
		if !seen[key] {
			seen[key] = true
			b.WriteString(" " + key + `="` + html.EscapeString(value) + `"`)
		}
	}
	name := token.Data
	media := name == "video" || name == "audio"
	for _, a := range token.Attr {
		value := strings.TrimSpace(a.Val)
		switch a.Key {
		case "title", "lang", "dir":
			add(a.Key, a.Val)
		case "align", "valign":
			add(a.Key, value)
		case "id", "name":
			// Where links go to, unless a heading has it.
			if a.Key == "name" && name != "a" || value == "" || x.used[value] {
				continue
			}
			x.used[value] = true
			add("id", value)
		case "width", "height":
			if n := strings.TrimSuffix(value, "%"); n != "" && strings.Trim(strings.TrimSuffix(n, "px"), "0123456789") == "" {
				add(a.Key, value)
			}
		case "colspan", "rowspan", "span", "start", "value":
			if value != "" && len(value) < 6 && strings.Trim(value, "0123456789") == "" {
				add(a.Key, value)
			}
		case "href":
			if name == "a" {
				if address := x.link(a.Val); address != "" {
					add(a.Key, address)
				}
			}
		case "src", "poster":
			if media || name == "source" || name == "track" {
				if address, kind := webAddress(a.Val); !x.o.Print && (kind == addressRelative || kind == addressWeb) {
					add(a.Key, address)
				}
			}
		case "srcset":
			if name == "source" && !x.o.Print {
				if set := pictureSet(a.Val); set != "" {
					add(a.Key, set)
				}
			}
		case "media", "type":
			if name == "source" {
				add(a.Key, a.Val)
			}
		case "kind", "srclang", "label":
			if name == "track" {
				add(a.Key, a.Val)
			}
		case "scope", "datetime":
			add(a.Key, value)
		case "loop", "muted":
			if media {
				add(a.Key, "")
			}
		case "open":
			if name == "details" {
				add(a.Key, "")
			}
		}
	}
	if media {
		add("controls", "")
		add("preload", "metadata")
	}
	if name == "details" && x.o.Print {
		add("open", "")
	}
	return b.String()
}

// pictureSet keeps the addresses of a srcset that a picture may have.
func pictureSet(s string) string {
	if strings.Contains(strings.ToLower(s), "data:") {
		return "" // its commas are not the set's
	}
	var kept []string
	for candidate := range strings.SplitSeq(s, ",") {
		fields := strings.Fields(candidate)
		if len(fields) == 0 || len(fields) > 2 {
			continue
		}
		address, kind := webAddress(fields[0])
		if kind != addressRelative && kind != addressWeb {
			continue
		}
		fields[0] = address
		kept = append(kept, strings.Join(fields, " "))
	}
	return strings.Join(kept, ", ")
}

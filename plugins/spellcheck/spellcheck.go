// Package spellcheck checks the spelling of text with the system's checker and
// the user's dictionaries: ISpellChecker on Windows, NSSpellChecker on macOS
// and Enchant on Linux, where it is installed. It has no dictionary of its own.
//
//	checker, err := spellcheck.New()
//	if err == nil {
//		options.Spelling = checker // of mdeditor.Options
//	}
//
// It is all Go: there is no JavaScript package and nothing to mygo.Use.
package spellcheck

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"unicode"
)

// Range is a misspelled word: its runes in the text, from Start up to End.
type Range = struct{ Start, End int }

// ErrClosed is what the methods of a closed Checker return.
var ErrClosed = errors.New("spellcheck: closed")

// A Checker checks spelling. Its methods may be called from any goroutine, but
// wait for the system: not from the main thread.
type Checker struct {
	sys  system
	all  []string // the languages there are dictionaries for
	user []string // the user's own of them
	once sync.Once

	mu      sync.Mutex
	last    []string // the languages of the last check, which Learn is for
	ignored map[string]bool
}

// system is a system's checker. A language is one of languages().
type system interface {
	// languages returns the languages there are dictionaries for, and the
	// user's own of them, preferred first.
	languages() (all, user []string, err error)
	// check returns the words of text misspelled in a language.
	check(ctx context.Context, text []rune, language string) ([]Range, error)
	suggest(ctx context.Context, word, language string) ([]string, error)
	learn(word, language string) error
	close()
}

// New opens the system's checker. Where there is none, or it has no dictionary,
// the error is errors.ErrUnsupported.
func New() (*Checker, error) {
	sys, err := open()
	if err != nil {
		return nil, err
	}
	all, user, err := sys.languages()
	if err == nil && len(all) == 0 {
		err = errors.ErrUnsupported
	}
	if err != nil {
		sys.close()
		return nil, err
	}
	if len(user) == 0 {
		if user = match([]string{"en-US", "en"}, all); len(user) == 0 {
			user = all[:1]
		}
	}
	return &Checker{sys: sys, all: all, user: user, ignored: map[string]bool{}}, nil
}

// Languages returns the tags of the languages there are dictionaries for.
func (c *Checker) Languages() []string { return slices.Clone(c.all) }

// Close lets go of the system's checker.
func (c *Checker) Close() { c.once.Do(c.sys.close) }

// Check returns the misspelled words of text, in order. languages are those the
// text may be in, as "en-US", none for the user's own: a word is misspelled
// when no language written in its script has it, and is left alone when there is
// no such language. Languages without a dictionary are left out.
func (c *Checker) Check(ctx context.Context, text string, languages []string) ([]Range, error) {
	runes := []rune(text)
	picked := c.pick(languages)
	c.mu.Lock()
	c.last = picked
	c.mu.Unlock()
	present := map[string]bool{}
	for _, w := range words(runes) {
		present[scriptOf(runes[w.Start:w.End])] = true
	}
	var out []Range
	for script := range present {
		var wrong []Range
		first := true
		for _, l := range picked {
			if languageScript(l) != script {
				continue
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			found, err := c.sys.check(ctx, runes, l)
			if err != nil {
				return nil, err
			}
			if first {
				wrong, first = found, false
			} else {
				wrong = slices.DeleteFunc(wrong, func(r Range) bool { return !overlaps(found, r) })
			}
			if len(wrong) == 0 {
				break
			}
		}
		for _, r := range wrong {
			if r.Start >= 0 && r.Start < r.End && r.End <= len(runes) && scriptOf(runes[r.Start:r.End]) == script {
				out = append(out, r)
			}
		}
	}
	c.mu.Lock()
	out = slices.DeleteFunc(out, func(r Range) bool { return c.ignored[string(runes[r.Start:r.End])] })
	c.mu.Unlock()
	slices.SortFunc(out, func(a, b Range) int { return a.Start - b.Start })
	return out, nil
}

// Suggest returns what a misspelled word may mean, the likeliest first, in the
// languages as Check takes them.
func (c *Checker) Suggest(ctx context.Context, word string, languages []string) ([]string, error) {
	var lists [][]string
	for _, l := range c.pick(languages) {
		if languageScript(l) != scriptOf([]rune(word)) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		found, err := c.sys.suggest(ctx, word, l)
		if err != nil {
			return nil, err
		}
		lists = append(lists, found)
	}
	// Each language's best before any one's second.
	var out []string
	for i, more := 0, true; more; i++ {
		more = false
		for _, list := range lists {
			if i < len(list) {
				more = true
				if s := list[i]; s != "" && s != word && !slices.Contains(out, s) {
					out = append(out, s)
				}
			}
		}
	}
	return out, nil
}

// Learn adds a word to the user's dictionary of the language last checked that
// is written in its script. Other apps use the dictionary too.
func (c *Checker) Learn(word string) error {
	l, err := c.languageOf(word)
	if err != nil {
		return err
	}
	return c.sys.learn(word, l)
}

// Ignore has a word pass in every language, for this Checker alone.
func (c *Checker) Ignore(word string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ignored[word] = true
	return nil
}

// languageOf returns the language whose dictionary takes a word.
func (c *Checker) languageOf(word string) (string, error) {
	script := scriptOf([]rune(word))
	c.mu.Lock()
	last := c.last
	c.mu.Unlock()
	for _, list := range [][]string{last, c.user, c.all} {
		for _, l := range list {
			if languageScript(l) == script {
				return l, nil
			}
		}
	}
	return "", errors.ErrUnsupported
}

func (c *Checker) pick(languages []string) []string {
	if len(languages) == 0 {
		return c.user
	}
	return match(languages, c.all)
}

func overlaps(list []Range, r Range) bool {
	return slices.ContainsFunc(list, func(o Range) bool { return o.Start < r.End && r.Start < o.End })
}

// match returns the languages of all that are the wanted ones: the same tag, or
// else the first of the same language and script.
func match(want, all []string) (out []string) {
	for _, w := range want {
		found := ""
		for _, l := range all {
			if strings.EqualFold(tag(l), tag(w)) {
				found = l
				break
			}
			if found == "" && base(l) == base(w) && languageScript(l) == languageScript(w) {
				found = l
			}
		}
		if found != "" && !slices.Contains(out, found) {
			out = append(out, found)
		}
	}
	return out
}

// tag writes the locale en_US.UTF-8 as en-US.
func tag(l string) string {
	l, _, _ = strings.Cut(l, ".")
	l, _, _ = strings.Cut(l, "@")
	return strings.ReplaceAll(l, "_", "-")
}

func base(l string) string {
	b, _, _ := strings.Cut(tag(l), "-")
	return strings.ToLower(b)
}

// scripts are those a checker's language may be written in, but for Latin.
var scripts = []struct {
	name      string
	table     *unicode.RangeTable
	languages string
}{
	{"Cyrl", unicode.Cyrillic, " ru uk be bg mk sr kk ky mn tg tt ba "},
	{"Grek", unicode.Greek, " el "},
	{"Hebr", unicode.Hebrew, " he iw yi "},
	{"Arab", unicode.Arabic, " ar fa ur ps ug sd ckb "},
	{"Deva", unicode.Devanagari, " hi mr ne kok sa "},
	{"Beng", unicode.Bengali, " bn as "},
	{"Guru", unicode.Gurmukhi, " pa "},
	{"Gujr", unicode.Gujarati, " gu "},
	{"Orya", unicode.Oriya, " or "},
	{"Taml", unicode.Tamil, " ta "},
	{"Telu", unicode.Telugu, " te "},
	{"Knda", unicode.Kannada, " kn "},
	{"Mlym", unicode.Malayalam, " ml "},
	{"Sinh", unicode.Sinhala, " si "},
	{"Thai", unicode.Thai, " th "},
	{"Armn", unicode.Armenian, " hy "},
	{"Geor", unicode.Georgian, " ka "},
	{"Ethi", unicode.Ethiopic, " am ti "},
	{"Hang", unicode.Hangul, " ko "},
	{"Hani", unicode.Han, " zh ja yue "},
}

// languageScript returns the script a language is written in.
func languageScript(l string) string {
	for part := range strings.SplitSeq(tag(l), "-") {
		if len(part) == 4 && unicode.IsLetter(rune(part[0])) {
			return strings.ToUpper(part[:1]) + strings.ToLower(part[1:])
		}
	}
	for _, s := range scripts {
		if strings.Contains(s.languages, " "+base(l)+" ") {
			return s.name
		}
	}
	return "Latn"
}

// scriptOf returns the script of a word's first letter, "" for one of another
// script or a word without letters.
func scriptOf(word []rune) string {
	for _, r := range word {
		if !unicode.IsLetter(r) {
			continue
		}
		if unicode.Is(unicode.Latin, r) {
			return "Latn"
		}
		for _, s := range scripts {
			if unicode.Is(s.table, r) {
				return s.name
			}
		}
		return ""
	}
	return ""
}

// words returns the words of text: letters with their marks, and the
// apostrophes between them.
func words(text []rune) (out []Range) {
	letter := func(i int) bool {
		return i >= 0 && i < len(text) && (unicode.IsLetter(text[i]) || unicode.IsMark(text[i]))
	}
	for i := 0; i < len(text); i++ {
		if !unicode.IsLetter(text[i]) {
			continue
		}
		start := i
		for letter(i) || i < len(text) && (text[i] == '\'' || text[i] == '’') && letter(i+1) {
			i++
		}
		out = append(out, Range{start, i})
	}
	return out
}

// utf16Map returns the rune each UTF-16 unit of text belongs to, and the count
// of runes after the last one.
func utf16Map(text []rune) []int {
	at := make([]int, 0, len(text)+1)
	for i, r := range text {
		at = append(at, i)
		if r > 0xFFFF {
			at = append(at, i)
		}
	}
	return append(at, len(text))
}

// runeRange converts a range of UTF-16 units, false for one outside the text.
func runeRange(at []int, start, length int) (Range, bool) {
	if start < 0 || length <= 0 || start >= len(at) || length > len(at)-1-start {
		return Range{}, false
	}
	return Range{at[start], at[start+length]}, true
}

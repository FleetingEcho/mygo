package richtext

import (
	"slices"
	"strconv"
	"strings"
	"unicode"
)

// writeDetached writes the whole document's export into the source, keeping the
// source's spelling of the lines that stand, for a document that Markdown does
// not read back exactly: a formula in a callout, a picture in a table's cell.
// The source goes back to following
// the document block by block as soon as all of it reads back.
func (s *MarkdownSource) writeDetached(version uint64) MarkdownSync {
	current := s.doc.Text()
	source := s.raw.String()
	written := s.mergeExport(source, s.written.markdown(true), current.markdown(true))
	if strings.HasSuffix(source, "\n") && written != "" && !strings.HasSuffix(written, "\n") {
		written += "\n"
	}
	s.lazy.Set(written)
	s.detached = mapInitialMarkdown(s, current) != nil
	if s.detached {
		mapInitialMarkdownDecoded(s)
	}
	s.written = current
	changed := written != source
	if changed {
		s.raw.Set(written)
	}
	s.rawSeen, s.richVersion = s.raw.Snapshot(), version
	return MarkdownSync{RawChanged: changed}
}

// mergeExport is the export after of a whole document, with the source's
// spelling of what is still as in before, the export of what source holds.
func (s *MarkdownSource) mergeExport(source, before, after string) string {
	written := keepDefinitions(source, s.mergeLineSpelling(source, before, after))
	// Line by line is the closer of the two for an edit within blocks; a
	// block that moved, or lines that only a block reads right, take the other.
	if merged, ok := s.mergeBlocks(source, after, linkDefinitions(source)); ok && linesKept(source, merged) > linesKept(source, written) {
		written = merged
	}
	written = matchBullets(source, written)
	// Lines kept of a block whose level changed would put it back.
	o := s.options.markdown()
	if plain := keepDefinitions(source, after); written != plain && !sameNesting(readMarkdown(written, o), readMarkdown(plain, o)) {
		return plain
	}
	return written
}

// mergeLineSpelling is after with the lines of source where they are still
// those of before, the export of what source holds.
func (s *MarkdownSource) mergeLineSpelling(source, before, after string) string {
	if strings.Contains(source, "\r") {
		return after
	}
	lines := func(text string) (all, with []string, at []int) {
		all = strings.Split(strings.Trim(text, "\n"), "\n")
		for i, line := range all {
			if strings.Trim(line, "> \t") != "" {
				with, at = append(with, line), append(at, i)
			}
		}
		return all, with, at
	}
	old, _, oldAt := lines(source)
	_, was, _ := lines(before)
	now, nowWith, nowAt := lines(after)
	if len(now) == 0 {
		return after
	}
	// source gives the line of the source that each line of before is: the
	// same place when they have as many, else the one with the same words.
	source1 := counting(len(was))
	if len(oldAt) != len(was) {
		_, with, _ := lines(source)
		source1 = matchKeys(lineKeys(with), lineKeys(was))
	}
	of := matchKeys(was, nowWith)
	for j, w := range of {
		if w >= 0 {
			of[j] = source1[w]
		}
	}
	if !slices.ContainsFunc(of, func(i int) bool { return i >= 0 }) {
		return after
	}
	want := s.shapeOf(after)
	for _, indent := range []bool{true, false} {
		merged := mergeLines(old, oldAt, now, nowAt, of, indent)
		if slices.Equal(s.shapeOf(merged), want) {
			return merged
		}
	}
	return after
}

// lineKeys names each line by its letters and digits, which spellings of
// Markdown share; a line of none, a rule or a fence, by what it is made of.
func lineKeys(lines []string) []string {
	keys := make([]string, len(lines))
	for i, line := range lines {
		key := strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return r
			}
			return -1
		}, line)
		if key == "" {
			switch body := strings.Trim(line, "> \t"); {
			case strings.HasPrefix(body, "```") || strings.HasPrefix(body, "~~~"):
				key = "```"
			case strings.HasPrefix(body, "|"):
				key = "|" + strconv.Itoa(strings.Count(body, "|"))
			case strings.Trim(body, "-*_ ") == "":
				key = "---"
			default:
				key = body
			}
		}
		keys[i] = key
	}
	return keys
}

// caretAtDifference reports whether the caret is in a paragraph of rich, the
// document's range [start, end], that markdown does not read back, or in an
// empty one: a state it may still be typing its way out of.
func (s *MarkdownSource) caretAtDifference(start, end int, rich Text, markdown string) bool {
	anchor, caret := s.doc.Selection()
	if anchor != caret || caret < start || caret > end {
		return false
	}
	want := strings.Split(rich.String(), "\n")
	got := strings.Split(readMarkdown(markdown, s.options.markdown()).String(), "\n")
	paragraph := strings.Count(s.doc.Text().Slice(start, caret).String(), "\n")
	if paragraph >= len(want) {
		return true
	}
	return want[paragraph] == "" || matchKeys(got, want)[paragraph] < 0
}

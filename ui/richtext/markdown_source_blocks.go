package richtext

import (
	"regexp"
	"slices"
	"strings"
)

// A source is merged with the export of an edited document block by block: a
// block the edit left alone is written as the author wrote it, wherever it
// went, and only what changed takes the export's spelling.

// sourceBlock is a paragraph, a list item, a heading, a fence and the like of
// a Markdown source, with the blank lines before it.
type sourceBlock struct {
	gap, lines []string
}

var (
	linkDefinitionLine = regexp.MustCompile(`^ {0,3}\[[^\^\]][^\]]*\]:\s*\S`)
	atxHeadingLine     = regexp.MustCompile(`^ {0,3}#{1,6}(\s|$)`)
	setextUnderline    = regexp.MustCompile(`^ {0,3}(=+|-+)\s*$`)
	thematicBreakLine  = regexp.MustCompile(`^ {0,3}((\*\s*){3,}|(-\s*){3,}|(_\s*){3,})$`)
	orderedMarker      = regexp.MustCompile(`^\d+([.)])`)
)

// fenceOf returns what closes the block that line opens whose blank lines are
// its own, or "".
func fenceOf(line string) string {
	body := strings.TrimLeft(line, "> \t")
	for _, mark := range []string{"```", "~~~"} {
		if strings.HasPrefix(body, mark) {
			return body[:len(body)-len(strings.TrimLeft(body, mark[:1]))]
		}
	}
	if strings.TrimSpace(body) == "$$" {
		return "$$"
	}
	return ""
}

// splitBlocks splits source into its blocks and the blank lines after the last.
func splitBlocks(source string) (blocks []sourceBlock, tail []string) {
	var gap []string
	fence, alone := "", false
	for line := range strings.SplitSeq(source, "\n") {
		if fence != "" {
			last := &blocks[len(blocks)-1]
			last.lines = append(last.lines, line)
			if body := strings.TrimSpace(strings.TrimLeft(line, "> \t")); strings.HasPrefix(body, fence) {
				fence, alone = "", true
			}
			continue
		}
		if strings.Trim(line, "> \t") == "" {
			gap = append(gap, line)
			continue
		}
		open := fenceOf(line)
		_, _, _, item := listItem(line)
		paragraph := len(blocks) > 0 && len(gap) == 0 && !alone
		if paragraph && setextUnderline.MatchString(line) {
			if _, _, _, listed := listItem(blocks[len(blocks)-1].lines[0]); !listed {
				last := &blocks[len(blocks)-1]
				last.lines = append(last.lines, line)
				alone = true
				continue
			}
		}
		single := atxHeadingLine.MatchString(line) || thematicBreakLine.MatchString(line) || linkDefinitionLine.MatchString(line)
		if !paragraph || item || single || open != "" {
			blocks = append(blocks, sourceBlock{gap: gap, lines: []string{line}})
			gap = nil
		} else {
			last := &blocks[len(blocks)-1]
			last.lines = append(last.lines, line)
		}
		fence, alone = open, single
	}
	return blocks, gap
}

// linkDefinitions returns the lines of source that define links.
func linkDefinitions(source string) []string {
	var out []string
	blocks, _ := splitBlocks(source)
	for _, b := range blocks {
		if linkDefinitionLine.MatchString(b.lines[0]) {
			out = append(out, b.lines...)
		}
	}
	return out
}

// keepDefinitions adds to written the link definitions of source that it
// lacks: the export writes every link inline, and a definition is the
// author's own line, which an edit elsewhere must not take away.
func keepDefinitions(source, written string) string {
	var lost []string
	has := linkDefinitions(written)
	for _, line := range linkDefinitions(source) {
		if !slices.Contains(has, line) {
			lost = append(lost, line)
		}
	}
	if len(lost) == 0 {
		return written
	}
	body := strings.TrimRight(written, "\n")
	end := written[len(body):]
	if body != "" {
		body += "\n\n"
	}
	return body + strings.Join(lost, "\n") + end
}

// linesKept counts the lines of source that written still has, wherever.
func linesKept(source, written string) int {
	left := map[string]int{}
	for line := range strings.SplitSeq(source, "\n") {
		if strings.Trim(line, "> \t") != "" {
			left[line]++
		}
	}
	kept := 0
	for line := range strings.SplitSeq(written, "\n") {
		if left[line] > 0 {
			left[line]--
			kept++
		}
	}
	return kept
}

// matchBullets gives a list item that source did not have the marker of the
// bullet before it: in Markdown another marker starts another list.
func matchBullets(source, written string) string {
	had := map[string]bool{}
	for line := range strings.SplitSeq(source, "\n") {
		had[line] = true
	}
	lines := strings.Split(written, "\n")
	markers := map[string]string{} // by indentation, of the list running
	for i, line := range lines {
		indent, marker, rest, ok := listItem(line)
		if !ok || orderedMarker.MatchString(marker) {
			// A line that is neither blank nor inside an item ends the lists.
			if !ok && strings.TrimSpace(line) != "" && strings.TrimLeft(line, " \t") == line {
				clear(markers)
			}
			continue
		}
		if before := markers[indent]; before != "" && !had[line] {
			marker = before[:1] + marker[1:]
			lines[i] = indent + marker + rest
		}
		markers[indent] = marker
	}
	return strings.Join(lines, "\n")
}

// blockKey is what the block of lines reads as among definitions, apart from
// where it stands in a list: its indentation and its number.
func (s *MarkdownSource) blockKey(lines []string, definitions string) string {
	text := strings.Join(lines, "\n")
	if indent, marker, rest, ok := listItem(lines[0]); ok {
		lines = slices.Clone(lines)
		lines[0] = orderedMarker.ReplaceAllString(marker, "1$1") + rest
		for i := 1; i < len(lines); i++ {
			lines[i] = strings.TrimPrefix(lines[i], indent)
		}
		text = strings.Join(lines, "\n")
	}
	return strings.Trim(readMarkdown(text+definitions, s.options.markdown()).markdown(true), "\n")
}

// mergeBlocks is after, the export of an edited source, with the source's own
// spelling of each block that reads the same, moved or not. definitions are
// the link definitions of the whole document, which source may refer to. ok is
// false when the result would not read as after does.
func (s *MarkdownSource) mergeBlocks(source, after string, definitions []string) (merged string, ok bool) {
	if strings.Contains(source, "\r") {
		return "", false
	}
	defined := ""
	if len(definitions) > 0 {
		defined = "\n\n" + strings.Join(definitions, "\n")
	}
	all, tail := splitBlocks(source)
	// Definitions are not of the export: each stays after the block it
	// followed.
	var old []sourceBlock
	followers := map[int][]sourceBlock{}
	for _, b := range all {
		if linkDefinitionLine.MatchString(b.lines[0]) {
			followers[len(old)-1] = append(followers[len(old)-1], b)
		} else {
			old = append(old, b)
		}
	}
	now, _ := splitBlocks(strings.Trim(after, "\n"))
	keys := func(blocks []sourceBlock) []string {
		out := make([]string, len(blocks))
		for i, b := range blocks {
			out[i] = s.blockKey(b.lines, defined)
		}
		return out
	}
	was, is := keys(old), keys(now)
	of := matchKeys(was, is)
	used := make([]bool, len(old))
	for _, i := range of {
		if i >= 0 {
			used[i] = true
		}
	}
	// A block that moved is no part of the common order.
	for j, i := range of {
		if i >= 0 {
			continue
		}
		for k, key := range was {
			if !used[k] && key == is[j] {
				of[j], used[k] = k, true
				break
			}
		}
	}
	if !slices.Contains(used, true) {
		return "", false
	}

	var out []string
	placed := map[int]bool{}
	define := func(i int) {
		for _, d := range followers[i] {
			if len(out) > 0 {
				out = append(out, d.gap...)
			}
			out = append(out, d.lines...)
		}
		placed[i] = true
	}
	define(-1)
	last := -1 // the source's block the one written before was
	for j := 0; j < len(now); {
		if i := of[j]; i >= 0 {
			gap := now[j].gap
			if i == last+1 && (j == 0 || of[j-1] == last) {
				gap = old[i].gap
			}
			if len(out) > 0 {
				out = append(out, gap...)
			}
			out = append(out, old[i].lines...)
			define(i)
			last = i
			j++
			continue
		}
		// The run of changed blocks, and the source's blocks it stands for.
		end := j
		for end < len(now) && of[end] < 0 {
			end++
		}
		next := len(old)
		if end < len(now) {
			next = of[end]
		}
		var replaced, changed []string
		var stood []int
		for i := last + 1; i < next; i++ {
			if !used[i] {
				if len(replaced) > 0 {
					replaced = append(replaced, old[i].gap...)
				}
				replaced = append(replaced, old[i].lines...)
				stood = append(stood, i)
			}
		}
		for k := j; k < end; k++ {
			if k > j {
				changed = append(changed, now[k].gap...)
			}
			changed = append(changed, now[k].lines...)
		}
		text := strings.Join(changed, "\n")
		gap := now[j].gap
		if len(stood) > 0 {
			before := strings.Join(replaced, "\n")
			text = s.mergeLineSpelling(before, s.blockKey(replaced, defined), text)
			gap = old[stood[0]].gap
		}
		if len(out) > 0 {
			out = append(out, gap...)
		}
		out = append(out, strings.Split(text, "\n")...)
		for _, i := range stood {
			define(i)
			last = i
		}
		j = end
	}
	// The definitions of the blocks that went stay all the same.
	for i := range old {
		if !placed[i] {
			define(i)
		}
	}
	merged = strings.Join(out, "\n")
	// Keep the author's final line ending, and blank lines.
	for range tail {
		merged += "\n"
	}
	if !slices.Equal(s.shapeOf(merged+defined), s.shapeOf(after+defined)) {
		return "", false
	}
	return merged, true
}

package main

import (
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mdeditor"
	"github.com/egoist/mygo/ui/richtext"
)

// chineseBlocks are the blocks of the slash menu in Chinese. Their keywords
// are the readings in pinyin, whole and by initials, and the English names:
// "/bt", "/biaoti" and "/h1" all find a heading.
func chineseBlocks() []mdeditor.SlashItem {
	names := [][3]string{
		{"正文", "普通段落", "zw zhengwen wenben text plain"},
		{"一级标题", "大标题", "bt1 biaoti1 yjbt yijibiaoti bt biaoti h1 heading"},
		{"二级标题", "中标题", "bt2 biaoti2 ejbt erjibiaoti bt biaoti h2 heading"},
		{"三级标题", "小标题", "bt3 biaoti3 sjbt sanjibiaoti bt biaoti h3 heading"},
		{"无序列表", "项目符号列表", "wxlb wuxuliebiao lb liebiao bullet list"},
		{"有序列表", "编号列表", "yxlb youxuliebiao lb liebiao bianhao numbered list"},
		{"待办事项", "可勾选的任务", "dbsx daibanshixiang db daiban rw renwu todo task check"},
		{"引用", "引用别人的话", "yy yinyong quote"},
		{"代码块", "带语法高亮的代码", "dmk daimakuai dm daima code"},
		{"表格", "选择行数和列数", "bg biaoge table"},
		{"分割线", "一条横线", "fgx fengexian hengxian divider hr rule"},
		{"图片", "选择一张图片", "tp tupian image picture photo"},
		{"提示框", "突出显示的说明", "tsk tishikuang ts tishi callout note"},
		{"公式", "TeX 数学公式", "gs gongshi shuxue math latex tex"},
		{"脚注", "文末的注释", "jz jiaozhu zhushi footnote"},
		{"目录", "指向各级标题的链接", "ml mulu toc contents"},
	}
	items := mdeditor.DefaultSlashItems()
	for i := range items {
		items[i].Title, items[i].Description, items[i].Keywords = names[i][0], names[i][1], names[i][2]
	}
	return items
}

// addCommands gives the editor its language's blocks, the app's own commands
// and the completions of notes and mentions.
func addCommands(o *mdeditor.Options, doc *mdeditor.Document, base string, open func(path string) error) *noteIndex {
	zh := strings.HasPrefix(ui.Current().Locale(), "zh")
	insert := func(layout string) func(*mdeditor.Document) {
		return func(d *mdeditor.Document) { d.InsertText(time.Now().Format(layout)) }
	}
	blocks := mdeditor.DefaultSlashItems()
	today := mdeditor.SlashItem{Title: "Today's date", Description: "Insert the date", Keywords: "date today now", Action: insert(time.DateOnly)}
	clock := mdeditor.SlashItem{Title: "Current time", Description: "Insert the date and time", Keywords: "time now clock", Action: insert("2006-01-02 15:04")}
	notesLabel, mentionLabel, missing := "Notes", "Mentions", "There is no note named “%s”"
	if zh {
		blocks = chineseBlocks()
		if o.Messages != nil {
			o.Messages.Blocks = blocks
			o.Messages.SlashStyle, o.Messages.SlashFilterHint, o.Messages.InsertBlock = "插入", "输入文字或拼音筛选…", "插入内容"
		}
		today.Title, today.Description, today.Keywords = "今天的日期", "插入日期", "rq riqi jt jintian date today"
		clock.Title, clock.Description, clock.Keywords = "当前时间", "插入日期和时间", "sj shijian dqsj dangqianshijian time now"
		notesLabel, mentionLabel, missing = "笔记", "提及", "没有找到名为“%s”的笔记"
	}
	o.Slash = append(slices.Clone(blocks), today, clock)
	notes := &noteIndex{base: base}
	notes.refresh()
	var people []string
	o.Completers = []mdeditor.Completer{
		{Triggers: []string{"[[", "【【"}, Label: notesLabel, Find: func(query string) []mdeditor.Completion {
			if query == "" {
				notes.refresh()
			}
			return notes.find(query)
		}},
		{Triggers: []string{"@", "＠"}, Label: mentionLabel, Find: func(query string) []mdeditor.Completion {
			if query == "" || people == nil {
				people = mentioned(doc.Text().String())
			}
			return mentions(people, query, time.Now(), zh)
		}},
	}
	report := o.OnError
	o.OpenWikiLink = func(name string) {
		if file, ok := notes.path(name); !ok {
			report(messageError(strings.Replace(missing, "%s", name, 1)))
		} else if err := open(file); err != nil {
			report(err)
		}
	}
	return notes
}

type messageError string

func (e messageError) Error() string { return string(e) }

const (
	// maxNotes and maxNoteFolders bound the walk of a folder that holds more
	// than notes.
	maxNotes       = 5000
	maxNoteFolders = 1000
)

// noteIndex knows the Markdown files under the document's folder.
type noteIndex struct {
	mu      sync.Mutex
	base    string
	walking bool
	files   []string // relative to base, with slashes
}

// refresh lists the files again, off the UI thread.
func (n *noteIndex) refresh() {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.base == "" || n.walking {
		return
	}
	n.walking = true
	base := n.base
	go func() {
		files := listNotes(base)
		n.mu.Lock()
		n.walking = false
		moved := n.base != base
		if !moved {
			n.files = files
		}
		n.mu.Unlock()
		if moved {
			n.refresh()
		}
	}()
}

// moveTo has the notes be those under base, which the document is in now.
func (n *noteIndex) moveTo(base string) {
	n.mu.Lock()
	n.base, n.files = base, nil
	n.mu.Unlock()
	n.refresh()
}

func listNotes(base string) (files []string) {
	folders := 0
	_ = filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if folders++; p != base && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules") {
				return fs.SkipDir
			} else if folders > maxNoteFolders {
				return fs.SkipAll
			}
			return nil
		}
		if ext := strings.ToLower(filepath.Ext(p)); ext == ".md" || ext == ".markdown" {
			if rel, err := filepath.Rel(base, p); err == nil {
				files = append(files, filepath.ToSlash(rel))
			}
			if len(files) == maxNotes {
				return fs.SkipAll
			}
		}
		return nil
	})
	return files
}

func (n *noteIndex) list() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.files
}

func noteName(file string) string { return strings.TrimSuffix(file, path.Ext(file)) }

// find returns the notes whose names hold query, those that start with it
// first. A name several folders have is written with its folder.
func (n *noteIndex) find(query string) []mdeditor.Completion {
	files := n.list()
	// What follows the name, a heading or another text, is the writer's.
	query = strings.ToLower(strings.TrimSpace(query))
	same := map[string]int{}
	for _, f := range files {
		same[strings.ToLower(path.Base(noteName(f)))]++
	}
	var first, rest []mdeditor.Completion
	for _, f := range files {
		name := noteName(f)
		title := path.Base(name)
		at := strings.Index(strings.ToLower(title), query)
		if at < 0 && !strings.Contains(strings.ToLower(name), query) {
			continue
		}
		c := mdeditor.Completion{Title: title, Link: richtext.WikiLink(title)}
		if dir := path.Dir(f); dir != "." {
			c.Subtitle = dir
		}
		if same[strings.ToLower(title)] > 1 {
			c.Link = richtext.WikiLink(name)
		}
		if at == 0 {
			first = append(first, c)
		} else {
			rest = append(rest, c)
		}
	}
	return append(first, rest...)
}

// path returns the file of the note a link names, with or without its folder.
func (n *noteIndex) path(name string) (string, bool) {
	name, _, _ = strings.Cut(name, "#")
	name = strings.TrimSpace(filepath.ToSlash(name))
	for _, whole := range []bool{true, false} {
		for _, f := range n.list() {
			full := noteName(f)
			if !whole {
				full = path.Base(full)
			}
			if strings.EqualFold(full, name) || strings.EqualFold(full+path.Ext(f), name) {
				return filepath.Join(n.base, filepath.FromSlash(f)), true
			}
		}
	}
	return "", false
}

var mentionPattern = regexp.MustCompile(`(?:^|[^A-Za-z0-9@])@([\p{L}\p{N}_][\p{L}\p{N}_-]*)`)

// mentioned returns the names already mentioned in text, each once.
func mentioned(text string) []string {
	names := []string{}
	seen := map[string]bool{}
	for _, m := range mentionPattern.FindAllStringSubmatch(text, -1) {
		if !seen[m[1]] {
			seen[m[1]] = true
			names = append(names, m[1])
		}
	}
	return names
}

// mentions returns the days and the names query finds.
func mentions(people []string, query string, now time.Time, zh bool) (found []mdeditor.Completion) {
	days := [][2]string{{"Today", "today"}, {"Tomorrow", "tomorrow"}, {"Yesterday", "yesterday"}}
	if zh {
		days = [][2]string{{"今天", "jt jintian today"}, {"明天", "mt mingtian tomorrow"}, {"昨天", "zt zuotian yesterday"}}
	}
	query = strings.ToLower(query)
	for _, p := range people {
		if strings.HasPrefix(strings.ToLower(p), query) && !strings.EqualFold(p, query) {
			found = append(found, mdeditor.Completion{Title: "@" + p, Text: "@" + p + " "})
		}
	}
	for i, add := range []int{0, 1, -1} {
		words := append(strings.Fields(days[i][1]), strings.ToLower(days[i][0]))
		if slices.ContainsFunc(words, func(w string) bool { return strings.HasPrefix(w, query) }) {
			date := now.AddDate(0, 0, add).Format(time.DateOnly)
			found = append(found, mdeditor.Completion{Title: days[i][0], Subtitle: date, Text: date})
		}
	}
	return found
}
